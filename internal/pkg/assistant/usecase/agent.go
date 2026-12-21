package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"bnn/internal/models"
	"bnn/internal/pkg/aitools"
	"bnn/internal/pkg/assistant"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

const (
	maxMessageLength = 8000
	maxRounds        = 10
	maxHistory       = 40
	autoTitleLength  = 50
	answerTimeout    = 3 * time.Minute

	rejectedResult = "Пользователь отклонил это действие. Не повторяй его без новой просьбы."
	unknownTool    = "Такого инструмента нет, используй только инструменты из списка."
	tooManyRounds  = "Я сделал слишком много шагов подряд и остановился. Напишите, если нужно продолжить."
	nowHint        = "\nСейчас %s (UTC)."
	openNoteHint   = "\nПользователь сейчас открыл заметку «%s» (id %s). Слова «сюда», «здесь», «эта заметка» относятся к ней."
	untitledNote   = "Без названия"

	unknownToolLabel = "unknown"
	resultOK         = "ok"
	resultError      = "error"
	reasonRateLimit  = "rate_limited"
	reasonChatBusy   = "chat_busy"
)

type resultLabel struct {
	err   error
	label string
}

var requestResults = []resultLabel{
	{models.ErrAIKeyInvalid, "key_invalid"},
	{models.ErrAINoCredits, "no_credits"},
	{models.ErrAIRateLimited, "rate_limited"},
	{models.ErrAIRequestRejected, "rejected"},
	{models.ErrAIProviderDown, "provider_down"},
	{context.DeadlineExceeded, "timeout"},
	{context.Canceled, "canceled"},
}

func (u *Usecase) SetChatFullAccess(ctx context.Context, userID, chatID uuid.UUID, enabled bool) (models.AIChat, error) {
	return u.repo.SetChatFullAccess(ctx, userID, chatID, enabled)
}

func (u *Usecase) SendMessage(ctx context.Context, userID, chatID uuid.UUID, text string, openNoteID uuid.UUID, stream assistant.ChatStream) error {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > maxMessageLength {
		return fmt.Errorf("%w: message must be from 1 to %d characters", models.ErrValidation, maxMessageLength)
	}

	release, err := u.begin(userID, chatID)
	if err != nil {
		return err
	}
	defer release()

	ctx, cancel := context.WithTimeout(ctx, answerTimeout)
	defer cancel()

	chat, history, err := u.loadChat(ctx, userID, chatID)
	if err != nil {
		return err
	}

	if calls := pendingCalls(history); len(calls) > 0 {
		rejected, err := u.answerCalls(ctx, stream, chatID, calls, rejectedResult)
		if err != nil {
			return err
		}
		history = append(history, rejected...)
	}

	userMsg, err := u.send(ctx, stream, models.AIMessage{ChatID: chatID, Role: "user", Content: text})
	if err != nil {
		return err
	}

	if err := u.repo.TouchChat(ctx, chatID, autoTitle(text)); err != nil {
		return err
	}

	return answerError(u.run(ctx, stream, chat, append(history, userMsg), openNoteID))
}

func (u *Usecase) ConfirmTools(ctx context.Context, userID, chatID uuid.UUID, approve bool, stream assistant.ChatStream) error {
	release, err := u.begin(userID, chatID)
	if err != nil {
		return err
	}
	defer release()

	ctx, cancel := context.WithTimeout(ctx, answerTimeout)
	defer cancel()

	chat, history, err := u.loadChat(ctx, userID, chatID)
	if err != nil {
		return err
	}

	calls := pendingCalls(history)
	if len(calls) == 0 {
		return models.ErrAINothingToConfirm
	}

	var results []models.AIMessage
	if approve {
		results, err = u.runCalls(ctx, stream, chat, calls)
	} else {
		results, err = u.answerCalls(ctx, stream, chatID, calls, rejectedResult)
	}
	if err != nil {
		return err
	}

	return answerError(u.run(ctx, stream, chat, append(history, results...), uuid.Nil))
}

func (u *Usecase) begin(userID, chatID uuid.UUID) (func(), error) {
	if u.limiter.Wait(userID) > 0 {
		u.metrics.ObserveRejected(reasonRateLimit)
		return nil, models.ErrAITooManyMessages
	}

	u.busyMu.Lock()
	defer u.busyMu.Unlock()

	if _, ok := u.busy[chatID]; ok {
		u.metrics.ObserveRejected(reasonChatBusy)
		return nil, models.ErrAIChatBusy
	}
	u.busy[chatID] = struct{}{}

	return func() {
		u.busyMu.Lock()
		defer u.busyMu.Unlock()
		delete(u.busy, chatID)
	}, nil
}

func (u *Usecase) loadChat(ctx context.Context, userID, chatID uuid.UUID) (models.AIChat, []models.AIMessage, error) {
	chat, err := u.repo.ReadChat(ctx, userID, chatID)
	if err != nil {
		return models.AIChat{}, nil, err
	}

	history, err := u.repo.ReadMessages(ctx, chatID)
	if err != nil {
		return models.AIChat{}, nil, err
	}

	return chat, history, nil
}

func (u *Usecase) run(ctx context.Context, stream assistant.ChatStream, chat models.AIChat, history []models.AIMessage, openNoteID uuid.UUID) error {
	req, err := u.completionRequest(ctx, chat, openNoteID)
	if err != nil {
		return err
	}

	for round := 1; round <= maxRounds; round++ {
		req.Messages = lastMessages(history)
		reply, err := u.complete(ctx, chat.Provider, req, stream)
		if err != nil {
			return err
		}

		reply.ChatID = chat.ID
		reply, err = u.send(ctx, stream, reply)
		if err != nil {
			return err
		}
		history = append(history, reply)

		if len(reply.ToolCalls) == 0 {
			u.metrics.ObserveRounds(round)
			return nil
		}
		if !chat.FullAccess && u.needsConfirmation(reply.ToolCalls) {
			u.metrics.ObserveRounds(round)
			return stream.Confirm(reply.ToolCalls)
		}

		results, err := u.runCalls(ctx, stream, chat, reply.ToolCalls)
		if err != nil {
			return err
		}
		history = append(history, results...)
	}

	u.metrics.ObserveRounds(maxRounds)
	_, err = u.send(ctx, stream, models.AIMessage{ChatID: chat.ID, Role: "assistant", Content: tooManyRounds})
	return err
}

func (u *Usecase) complete(ctx context.Context, provider string, req assistant.CompletionRequest, stream assistant.ChatStream) (models.AIMessage, error) {
	start := time.Now()
	reply, err := u.model.Complete(ctx, req, stream.Delta)
	u.metrics.ObserveRequest(provider, requestResult(err), time.Since(start))

	return reply, err
}

func (u *Usecase) completionRequest(ctx context.Context, chat models.AIChat, openNoteID uuid.UUID) (assistant.CompletionRequest, error) {
	provider, ok := findProvider(chat.Provider)
	if !ok {
		return assistant.CompletionRequest{}, models.ErrAIProviderNotFound
	}

	model, encryptedKey, err := u.repo.ReadConnectionKey(ctx, chat.UserID, chat.Provider)
	if err != nil {
		return assistant.CompletionRequest{}, err
	}

	apiKey, err := u.box.Open(encryptedKey, keyContext(chat.UserID, chat.Provider))
	if err != nil {
		return assistant.CompletionRequest{}, fmt.Errorf("decrypt ai key: %w", err)
	}

	return assistant.CompletionRequest{
		BaseURL:       provider.baseURL,
		APIKey:        string(apiKey),
		Model:         model,
		System:        u.systemPrompt(ctx, chat.UserID, openNoteID),
		Tools:         u.tools,
		KeepReasoning: provider.keepReasoning,
	}, nil
}

func (u *Usecase) systemPrompt(ctx context.Context, userID, openNoteID uuid.UUID) string {
	prompt := aitools.Instructions + fmt.Sprintf(nowHint, u.now().UTC().Format(time.RFC3339))
	if openNoteID == uuid.Nil {
		return prompt
	}

	note, err := u.notes.GetNote(ctx, userID, openNoteID)
	if err != nil {
		return prompt
	}

	return prompt + fmt.Sprintf(openNoteHint, lo.CoalesceOrEmpty(note.Title, untitledNote), note.ID)
}

func (u *Usecase) needsConfirmation(calls []models.AIToolCall) bool {
	return lo.SomeBy(calls, func(c models.AIToolCall) bool {
		tool, ok := u.findTool(c.Name)
		return ok && !tool.ReadOnly
	})
}

func (u *Usecase) runCalls(ctx context.Context, stream assistant.ChatStream, chat models.AIChat, calls []models.AIToolCall) ([]models.AIMessage, error) {
	results := make([]models.AIMessage, 0, len(calls))
	for _, call := range calls {
		result, err := u.send(ctx, stream, models.AIMessage{
			ChatID:     chat.ID,
			Role:       "tool",
			Content:    u.runCall(ctx, chat.UserID, call),
			ToolCallID: call.ID,
		})
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	return results, nil
}

func (u *Usecase) runCall(ctx context.Context, userID uuid.UUID, call models.AIToolCall) string {
	tool, ok := u.findTool(call.Name)
	if !ok {
		u.metrics.ObserveToolCall(unknownToolLabel, resultError)
		return unknownTool
	}

	text, err := tool.Run(ctx, userID, json.RawMessage(call.Arguments))
	if err != nil {
		u.metrics.ObserveToolCall(tool.Name, resultError)
		return "Ошибка: " + err.Error()
	}

	u.metrics.ObserveToolCall(tool.Name, resultOK)
	return text
}

func (u *Usecase) answerCalls(ctx context.Context, stream assistant.ChatStream, chatID uuid.UUID, calls []models.AIToolCall, content string) ([]models.AIMessage, error) {
	results := make([]models.AIMessage, 0, len(calls))
	for _, call := range calls {
		result, err := u.send(ctx, stream, models.AIMessage{ChatID: chatID, Role: "tool", Content: content, ToolCallID: call.ID})
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	return results, nil
}

func (u *Usecase) findTool(name string) (aitools.Tool, bool) {
	return lo.Find(u.tools, func(t aitools.Tool) bool { return t.Name == name })
}

func (u *Usecase) send(ctx context.Context, stream assistant.ChatStream, msg models.AIMessage) (models.AIMessage, error) {
	msg.ID = uuid.NewV4()
	saved, err := u.repo.AddMessage(ctx, msg)
	if err != nil {
		return models.AIMessage{}, err
	}

	return saved, stream.Message(saved)
}

func requestResult(err error) string {
	if err == nil {
		return resultOK
	}

	known, ok := lo.Find(requestResults, func(r resultLabel) bool { return errors.Is(err, r.err) })
	if !ok {
		return resultError
	}

	return known.label
}

func answerError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return models.ErrAITimeout
	}

	return err
}

func pendingCalls(history []models.AIMessage) []models.AIToolCall {
	request, at, ok := lo.FindLastIndexOf(history, func(m models.AIMessage) bool { return len(m.ToolCalls) > 0 })
	if !ok {
		return nil
	}

	answered := lo.FilterMap(history[at+1:], func(m models.AIMessage, _ int) (string, bool) {
		return m.ToolCallID, m.Role == "tool"
	})
	return lo.Reject(request.ToolCalls, func(c models.AIToolCall, _ int) bool { return lo.Contains(answered, c.ID) })
}

func lastMessages(history []models.AIMessage) []models.AIMessage {
	start := max(0, len(history)-maxHistory)
	for start > 0 && history[start].Role != "user" {
		start--
	}

	return history[start:]
}

func autoTitle(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	line = strings.TrimSpace(line)
	if utf8.RuneCountInString(line) <= autoTitleLength {
		return line
	}

	return string([]rune(line)[:autoTitleLength]) + "…"
}
