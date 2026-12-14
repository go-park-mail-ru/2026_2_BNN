package coderun

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"bnn/internal/models"
	notesusecase "bnn/internal/pkg/notes/usecase"
	"bnn/internal/pkg/utils/ctxutil"
	"bnn/internal/pkg/utils/httpjson"
	"bnn/internal/pkg/utils/ratelimit"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/mux"
	uuid "github.com/satori/go.uuid"
	"golang.org/x/time/rate"
)

const (
	tokenIssuer    = "bnn-code-run"
	runTTL         = 15 * time.Minute
	requestTimeout = 12 * time.Second
	maxBodyBytes   = 400 << 10
	maxStdinBytes  = 64 << 10
	maxSourceBytes = 100_000
)

type NoteReader interface {
	GetNote(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error)
	CheckAccess(ctx context.Context, userID, noteID uuid.UUID) (string, error)
}

type Handler struct {
	notes   NoteReader
	runner  *onlineCompiler
	signKey []byte
	starts  *ratelimit.Limiter
	polls   *ratelimit.Limiter
}

type target struct {
	userID  uuid.UUID
	noteID  uuid.UUID
	blockID uuid.UUID
}

type startRequest struct {
	ExpectedBlockVersion int64  `json:"expected_block_version"`
	Stdin                string `json:"stdin"`
}

type runClaims struct {
	jwt.RegisteredClaims
	NoteID       string `json:"note_id"`
	BlockID      string `json:"block_id"`
	BlockVersion int64  `json:"block_version"`
}

type runView struct {
	RunID         string `json:"run_id,omitempty"`
	State         string `json:"state"`
	BlockVersion  int64  `json:"block_version"`
	Stdout        string `json:"stdout,omitempty"`
	Stderr        string `json:"stderr,omitempty"`
	CompileOutput string `json:"compile_output,omitempty"`
	TimeSeconds   string `json:"time_seconds,omitempty"`
}

type runError struct {
	Code                string `json:"code"`
	CurrentBlockVersion int64  `json:"current_block_version,omitempty"`
	RetryAfterSeconds   int    `json:"retry_after_seconds,omitempty"`
}

func NewHandler(notes NoteReader, apiKey, signKey string) *Handler {
	return &Handler{
		notes:   notes,
		runner:  newOnlineCompiler(strings.TrimSpace(apiKey)),
		signKey: []byte(strings.TrimSpace(signKey)),
		starts:  ratelimit.New(rate.Every(6*time.Second), 2, 10*time.Minute),
		polls:   ratelimit.New(rate.Limit(2), 5, 10*time.Minute),
	}
}

func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	target, ok := h.requestTarget(w, r)
	if !ok {
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		httpjson.RequestError(w, r, err)
		return
	}

	var req startRequest
	if !utf8.Valid(body) || json.Unmarshal(body, &req) != nil || req.ExpectedBlockVersion <= 0 ||
		len(req.Stdin) > maxStdinBytes || strings.ContainsRune(req.Stdin, 0) {
		writeJSON(w, http.StatusBadRequest, runError{Code: "invalid_run_request"})
		return
	}
	if !allow(w, h.starts, target.userID) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	note, err := h.notes.GetNote(ctx, target.userID, target.noteID)
	if !allowRole(w, r, ctx, note.Role, err) {
		return
	}

	index := slices.IndexFunc(note.Blocks, func(block models.Block) bool {
		return block.ID == target.blockID
	})
	if index < 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	block := note.Blocks[index]
	if block.Version != req.ExpectedBlockVersion {
		writeJSON(w, http.StatusConflict, runError{
			Code:                "block_version_conflict",
			CurrentBlockVersion: block.Version,
		})
		return
	}

	var content struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		Language string `json:"language"`
	}
	if !utf8.Valid(block.Content) || json.Unmarshal(block.Content, &content) != nil ||
		content.Type != "code" || strings.TrimSpace(content.Text) == "" ||
		len(content.Text) > maxSourceBytes || strings.ContainsRune(content.Text, 0) {
		writeJSON(w, http.StatusUnprocessableEntity, runError{Code: "invalid_code_block"})
		return
	}

	id := languageID(content.Language)
	if id == 0 {
		writeJSON(w, http.StatusUnprocessableEntity, runError{Code: "unsupported_language"})
		return
	}

	token, err := h.runner.submit(ctx, id, content.Text, req.Stdin)
	if err != nil {
		writeUpstreamError(w, r, err)
		return
	}

	claims := runClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   target.userID.String(),
			ID:        token.String(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(runTTL)),
		},
		NoteID:       target.noteID.String(),
		BlockID:      target.blockID.String(),
		BlockVersion: block.Version,
	}
	runID, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(h.signKey)
	if err != nil {
		httpjson.ResponseError(w, r, err)
		return
	}

	w.Header().Set("Location", r.URL.Path+"/"+runID)
	writeJSON(w, http.StatusAccepted, runView{
		RunID: runID, State: "queued", BlockVersion: block.Version,
	})
}

func (h *Handler) Result(w http.ResponseWriter, r *http.Request) {
	target, ok := h.requestTarget(w, r)
	if !ok {
		return
	}

	runID := mux.Vars(r)["runID"]
	if len(runID) > 1024 {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	var claims runClaims
	_, err := jwt.ParseWithClaims(runID, &claims, func(*jwt.Token) (any, error) {
		return h.signKey, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuer), jwt.WithExpirationRequired())
	if err != nil || claims.Subject != target.userID.String() ||
		claims.NoteID != target.noteID.String() || claims.BlockID != target.blockID.String() {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	token, err := uuid.FromString(claims.ID)
	if err != nil || token == uuid.Nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if !allow(w, h.polls, target.userID) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	role, err := h.notes.CheckAccess(ctx, target.userID, target.noteID)
	if !allowRole(w, r, ctx, role, err) {
		return
	}

	result, err := h.runner.result(ctx, token)
	if err != nil {
		writeUpstreamError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, runView{
		State:         runState(result.Status.ID),
		BlockVersion:  claims.BlockVersion,
		Stdout:        string(result.Stdout),
		Stderr:        string(result.Stderr),
		CompileOutput: string(result.CompileOutput),
		TimeSeconds:   result.Time,
	})
}

func (h *Handler) requestTarget(w http.ResponseWriter, r *http.Request) (target, bool) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return target{}, false
	}
	if h.runner.key == "" || len(h.signKey) < 32 {
		writeJSON(w, http.StatusServiceUnavailable, runError{Code: "execution_disabled"})
		return target{}, false
	}

	vars := mux.Vars(r)
	noteID, noteErr := uuid.FromString(vars["id"])
	blockID, blockErr := uuid.FromString(vars["blockID"])
	if noteErr != nil || blockErr != nil || noteID == uuid.Nil || blockID == uuid.Nil {
		writeJSON(w, http.StatusBadRequest, runError{Code: "invalid_id"})
		return target{}, false
	}
	return target{userID: userID, noteID: noteID, blockID: blockID}, true
}

func allowRole(w http.ResponseWriter, r *http.Request, ctx context.Context, role string, err error) bool {
	switch {
	case r.Context().Err() != nil:
		return false
	case errors.Is(err, models.ErrNoteNotFound):
		w.WriteHeader(http.StatusNotFound)
	case errors.Is(err, models.ErrForbidden):
		w.WriteHeader(http.StatusForbidden)
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		writeJSON(w, http.StatusGatewayTimeout, runError{Code: "notes_timeout"})
	case err != nil:
		httpjson.ResponseError(w, r, err)
	case role != notesusecase.RoleOwner && role != notesusecase.RoleEditor:
		w.WriteHeader(http.StatusForbidden)
	default:
		return true
	}
	return false
}

func runState(status int) string {
	switch status {
	case 1:
		return "queued"
	case 2:
		return "running"
	case 3:
		return "succeeded"
	case 5:
		return "timed_out"
	case 6:
		return "compile_error"
	case 7, 8, 9, 10, 11, 12:
		return "runtime_error"
	default:
		return "failed"
	}
}

func allow(w http.ResponseWriter, limiter *ratelimit.Limiter, userID uuid.UUID) bool {
	delay := limiter.Wait(userID)
	if delay == 0 {
		return true
	}
	writeRetry(w, http.StatusTooManyRequests, "user_rate_limited", int(math.Ceil(delay.Seconds())))
	return false
}

func writeUpstreamError(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil {
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		writeJSON(w, http.StatusGatewayTimeout, runError{Code: "provider_timeout"})
		return
	}

	var apiErr *upstreamError
	if errors.As(err, &apiErr) {
		switch apiErr.status {
		case http.StatusNotFound:
			if r.Method == http.MethodGet {
				w.WriteHeader(http.StatusNotFound)
				return
			}
		case http.StatusTooManyRequests:
			writeRetry(w, http.StatusTooManyRequests, "provider_rate_limited", apiErr.retryAfter)
			return
		case http.StatusServiceUnavailable:
			writeRetry(w, http.StatusServiceUnavailable, "provider_busy", apiErr.retryAfter)
			return
		case http.StatusGatewayTimeout:
			writeJSON(w, http.StatusGatewayTimeout, runError{Code: "provider_timeout"})
			return
		}
	}
	writeJSON(w, http.StatusBadGateway, runError{Code: "provider_unavailable"})
}

func writeRetry(w http.ResponseWriter, status int, code string, seconds int) {
	if seconds > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
	}
	writeJSON(w, status, runError{Code: code, RetryAfterSeconds: seconds})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
