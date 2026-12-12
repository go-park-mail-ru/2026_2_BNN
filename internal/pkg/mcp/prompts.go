package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	dailySummaryPrompt = `Сделай короткую сводку по моим заметкам за сегодня.
1. Вызови list_notifications и перескажи, что изменилось в общих заметках и кто это сделал.
2. Вызови list_notes и назови заметки, которые менялись сегодня.
3. Вызови list_open_tasks и перечисли самые важные невыполненные пункты.
Пиши кратко, списком. Ничего не меняй в заметках.`

	openTasksPrompt = `Покажи, что мне осталось сделать.
Вызови list_open_tasks, сгруппируй пункты по заметкам и предложи, с чего начать.
Ничего не отмечай сам: если я попрошу отметить пункты, используй set_checklist_items.`
)

func registerPrompts(server *mcp.Server) {
	server.AddPrompt(&mcp.Prompt{
		Name:        "daily_summary",
		Title:       "Сводка за день",
		Description: "Что изменилось в заметках и что осталось сделать",
	}, textPrompt(dailySummaryPrompt))

	server.AddPrompt(&mcp.Prompt{
		Name:        "open_tasks",
		Title:       "Что осталось сделать",
		Description: "Невыполненные пункты чек-листов по всем заметкам",
	}, textPrompt(openTasksPrompt))
}

func textPrompt(text string) mcp.PromptHandler {
	return func(context.Context, *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{
			Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: text}}},
		}, nil
	}
}
