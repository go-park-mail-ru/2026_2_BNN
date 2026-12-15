package coderun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/mocks"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/mux"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const (
	validRequest = `{"expected_block_version":7,"stdin":"6 7\n"}`
	validCode    = `{"type":"code","text":"print(input())","language":"python"}`
)

type runFixture struct {
	handler *Handler
	notes   *mocks.MockUsecase
	router  *mux.Router
	user    uuid.UUID
	note    models.Note
	path    string
}

func newRunFixture(t *testing.T) *runFixture {
	t.Helper()
	notes := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(notes, "test-key", strings.Repeat("x", 32))
	h.runner.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected request to OnlineCompiler")
		return nil, nil
	})
	router := mux.NewRouter()
	const route = "/api/notes/{id}/blocks/{blockID}/runs"
	router.HandleFunc(route, h.Start).Methods(http.MethodPost)
	router.HandleFunc(route+"/{runID}", h.Result).Methods(http.MethodGet)
	block := models.Block{ID: uuid.NewV4(), Version: 7, Content: []byte(validCode)}
	note := models.Note{ID: uuid.NewV4(), Role: "owner", Blocks: []models.Block{block}}
	return &runFixture{
		handler: h, notes: notes, router: router, user: uuid.NewV4(), note: note,
		path: fmt.Sprintf("/api/notes/%s/blocks/%s/runs", note.ID, block.ID),
	}
}

func (f *runFixture) request(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if f.user != uuid.Nil {
		r = r.WithContext(ctxutil.WithUserID(r.Context(), f.user))
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, r)
	return w
}

func (f *runFixture) start(t *testing.T) string {
	t.Helper()
	f.notes.EXPECT().GetNote(gomock.Any(), f.user, f.note.ID).Return(f.note, nil)
	token := uuid.NewV4()
	f.handler.runner.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var payload submitRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
		require.Equal(t, "print(input())", string(payload.SourceCode))
		require.Equal(t, "6 7\n", string(payload.Stdin))
		require.Equal(t, 71, payload.LanguageID)
		return providerResponse(201, `{"token":"`+token.String()+`"}`), nil
	})

	res := f.request("POST", f.path, validRequest)
	require.Equal(t, http.StatusAccepted, res.Code)
	require.Equal(t, "no-store", res.Header().Get("Cache-Control"))
	var run runView
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &run))
	require.NotEmpty(t, run.RunID)
	require.JSONEq(t, `{"state":"queued","block_version":7,"run_id":"`+run.RunID+`"}`, res.Body.String())
	require.Equal(t, f.path+"/"+run.RunID, res.Header().Get("Location"))
	f.handler.runner.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/api/judge0/submissions/"+token.String(), r.URL.Path)
		return providerResponse(200, `{"status":{"id":3},"stdout":"NDIK","time":"0.02"}`), nil
	})
	return res.Header().Get("Location")
}

func TestRunLifecycle(t *testing.T) {
	f := newRunFixture(t)
	f.note.Role = "editor"
	path := f.start(t)
	f.note.Blocks[0].Version++
	f.notes.EXPECT().CheckAccess(gomock.Any(), f.user, f.note.ID).Return("editor", nil).Times(3)
	completed := f.handler.runner.http.Transport
	for _, state := range []struct {
		id   int
		name string
	}{{1, "queued"}, {2, "running"}} {
		f.handler.runner.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return providerResponse(200, fmt.Sprintf(`{"status":{"id":%d},"stdout":null}`, state.id)), nil
		})
		res := f.request("GET", path, "")
		require.Equal(t, 200, res.Code)
		require.JSONEq(t, `{"state":"`+state.name+`","block_version":7}`, res.Body.String())
	}
	f.handler.runner.http.Transport = completed
	res := f.request("GET", path, "")
	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, "no-store", res.Header().Get("Cache-Control"))
	require.JSONEq(t, `{"state":"succeeded","block_version":7,"stdout":"42\n","time_seconds":"0.02"}`, res.Body.String())
}

func TestRunFailures(t *testing.T) {
	for _, tc := range []struct {
		response string
		expected string
	}{
		{`{"status":{"id":5}}`, `{"state":"timed_out","block_version":7}`},
		{`{"status":{"id":6},"compile_output":"ZXJy"}`, `{"state":"compile_error","block_version":7,"compile_output":"err"}`},
		{`{"status":{"id":11},"stderr":"ZXJy"}`, `{"state":"runtime_error","block_version":7,"stderr":"err"}`},
		{`{"status":{"id":13}}`, `{"state":"failed","block_version":7}`},
	} {
		f := newRunFixture(t)
		path := f.start(t)
		f.notes.EXPECT().CheckAccess(gomock.Any(), f.user, f.note.ID).Return("owner", nil)
		f.handler.runner.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return providerResponse(200, tc.response), nil
		})
		res := f.request("GET", path, "")
		require.Equal(t, 200, res.Code)
		require.JSONEq(t, tc.expected, res.Body.String())
	}
}

func TestStartInvalidRequest(t *testing.T) {
	f := newRunFixture(t)
	for _, body := range []string{
		"{", "{}", string([]byte{0xff}), `{"expected_block_version":0}`,
		`{"expected_block_version":7,"stdin":"\u0000"}`,
		`{"expected_block_version":7,"stdin":"` + strings.Repeat("a", 65537) + `"}`,
	} {
		res := f.request("POST", f.path, body)
		require.Equal(t, 400, res.Code)
		require.JSONEq(t, `{"code":"invalid_run_request"}`, res.Body.String())
	}
	require.Equal(t, 413, f.request("POST", f.path, strings.Repeat("a", 400*1024+1)).Code)
	badPath := strings.Replace(f.path, f.note.ID.String(), "not-a-uuid", 1)
	res := f.request("POST", badPath, validRequest)
	require.Equal(t, 400, res.Code)
	require.JSONEq(t, `{"code":"invalid_id"}`, res.Body.String())

	f.handler.signKey = []byte("short")
	res = f.request("POST", f.path, validRequest)
	require.Equal(t, 503, res.Code)
	require.JSONEq(t, `{"code":"execution_disabled"}`, res.Body.String())
	f.user = uuid.Nil
	require.Equal(t, 401, f.request("POST", f.path, validRequest).Code)
}

func TestStartRejectsUnsuitableBlock(t *testing.T) {
	for _, tc := range []struct {
		name, content, expected string
	}{
		{"not code", `{"type":"text","text":"hi"}`, "invalid_code_block"},
		{"empty", `{"type":"code","text":"  "}`, "invalid_code_block"},
		{"malformed", "{", "invalid_code_block"},
		{"too large", `{"type":"code","text":"` + strings.Repeat("a", 100001) + `"}`, "invalid_code_block"},
		{"unsupported", `{"type":"code","text":"puts 42","language":"ruby"}`, "unsupported_language"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRunFixture(t)
			f.note.Blocks[0].Content = []byte(tc.content)
			f.notes.EXPECT().GetNote(gomock.Any(), f.user, f.note.ID).Return(f.note, nil)
			res := f.request("POST", f.path, validRequest)
			require.Equal(t, 422, res.Code)
			require.JSONEq(t, `{"code":"`+tc.expected+`"}`, res.Body.String())
		})
	}
}

func TestStartVersionAndMembership(t *testing.T) {
	f := newRunFixture(t)
	f.notes.EXPECT().GetNote(gomock.Any(), f.user, f.note.ID).Return(f.note, nil).Times(2)
	res := f.request("POST", f.path, `{"expected_block_version":6}`)
	require.Equal(t, 409, res.Code)
	require.JSONEq(t, `{"code":"block_version_conflict","current_block_version":7}`, res.Body.String())
	other := strings.Replace(f.path, f.note.Blocks[0].ID.String(), uuid.NewV4().String(), 1)
	require.Equal(t, 404, f.request("POST", other, validRequest).Code)
}

func TestRunAccess(t *testing.T) {
	for _, tc := range []struct {
		name, role string
		err        error
		status     int
	}{
		{"viewer", "viewer", nil, 403},
		{"revoked", "", models.ErrForbidden, 403},
		{"deleted", "", models.ErrNoteNotFound, 404},
		{"timeout", "", context.DeadlineExceeded, 504},
		{"unavailable", "", errors.New("notes unavailable"), 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRunFixture(t)
			path := f.start(t)
			f.notes.EXPECT().CheckAccess(gomock.Any(), f.user, f.note.ID).Return(tc.role, tc.err)
			f.note.Role = tc.role
			f.notes.EXPECT().GetNote(gomock.Any(), f.user, f.note.ID).Return(f.note, tc.err)
			require.Equal(t, tc.status, f.request("POST", f.path, validRequest).Code)
			require.Equal(t, tc.status, f.request("GET", path, "").Code)
		})
	}
}

func TestRunIDBoundToUserAndBlock(t *testing.T) {
	f := newRunFixture(t)
	path := f.start(t)
	for _, id := range []uuid.UUID{f.note.ID, f.note.Blocks[0].ID} {
		other := strings.Replace(path, id.String(), uuid.NewV4().String(), 1)
		require.Equal(t, 404, f.request("GET", other, "").Code)
	}
	require.Equal(t, 404, f.request("GET", path+"bad", "").Code)
	require.Equal(t, 404, f.request("GET", f.path+"/"+strings.Repeat("a", 1025), "").Code)

	var claims runClaims
	_, err := jwt.ParseWithClaims(strings.TrimPrefix(path, f.path+"/"), &claims, func(*jwt.Token) (any, error) {
		return f.handler.signKey, nil
	})
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(15*time.Minute), claims.ExpiresAt.Time, 5*time.Second)
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(f.handler.signKey)
	require.NoError(t, err)
	require.Equal(t, 404, f.request("GET", f.path+"/"+expired, "").Code)

	f.user = uuid.NewV4()
	require.Equal(t, 404, f.request("GET", path, "").Code)
}

func TestProviderErrors(t *testing.T) {
	for _, tc := range []struct {
		name             string
		provider, status int
		code             string
	}{
		{"limit", 429, 429, "provider_rate_limited"},
		{"busy", 503, 503, "provider_busy"},
		{"timeout", 504, 504, "provider_timeout"},
		{"bad key", 401, 502, "provider_unavailable"},
		{"missing", 404, 404, ""},
		{"deadline", 0, 504, "provider_timeout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRunFixture(t)
			path := f.start(t)
			f.notes.EXPECT().CheckAccess(gomock.Any(), f.user, f.note.ID).Return("owner", nil)
			f.handler.runner.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				if tc.provider == 0 {
					return nil, context.DeadlineExceeded
				}
				res := providerResponse(tc.provider, "private provider message")
				res.Header.Set("Retry-After", "12")
				return res, nil
			})
			res := f.request("GET", path, "")
			require.Equal(t, tc.status, res.Code)
			if tc.status == 404 {
				require.Empty(t, res.Body.String())
				return
			}
			expected := runError{Code: tc.code}
			if tc.status == 429 || tc.status == 503 {
				expected.RetryAfterSeconds = 12
				require.Equal(t, "12", res.Header().Get("Retry-After"))
			}
			raw, err := json.Marshal(expected)
			require.NoError(t, err)
			require.JSONEq(t, string(raw), res.Body.String())
		})
	}
}

func TestStartLimitPerUser(t *testing.T) {
	f := newRunFixture(t)
	f.notes.EXPECT().GetNote(gomock.Any(), f.user, f.note.ID).Return(f.note, nil).Times(2)
	f.handler.runner.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return providerResponse(404, ""), nil
	})
	for range 2 {
		res := f.request("POST", f.path, validRequest)
		require.Equal(t, 502, res.Code)
		require.JSONEq(t, `{"code":"provider_unavailable"}`, res.Body.String())
	}
	limited := f.request("POST", f.path, validRequest)
	require.Equal(t, 429, limited.Code)
	require.NotEmpty(t, limited.Header().Get("Retry-After"))
	var body runError
	require.NoError(t, json.Unmarshal(limited.Body.Bytes(), &body))
	require.Equal(t, "user_rate_limited", body.Code)
	require.Positive(t, body.RetryAfterSeconds)
	f.user = uuid.NewV4()
	f.start(t)
}

func TestConcurrentRuns(t *testing.T) {
	shared := newRunFixture(t)
	shared.handler.runner.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			return providerResponse(201, `{"token":"`+uuid.NewV4().String()+`"}`), nil
		}
		return providerResponse(200, `{"status":{"id":3},"stdout":"NDIK"}`), nil
	})
	for i := range 5 {
		t.Run(fmt.Sprintf("user%d", i), func(t *testing.T) {
			t.Parallel()
			f := *shared
			f.user = uuid.NewV4()
			f.notes.EXPECT().GetNote(gomock.Any(), f.user, f.note.ID).Return(f.note, nil)
			f.notes.EXPECT().CheckAccess(gomock.Any(), f.user, f.note.ID).Return("owner", nil)
			start := f.request("POST", f.path, validRequest)
			require.Equal(t, 202, start.Code)
			result := f.request("GET", start.Header().Get("Location"), "")
			require.Equal(t, 200, result.Code)
			require.JSONEq(t, `{"state":"succeeded","block_version":7,"stdout":"42\n"}`, result.Body.String())
		})
	}
}
