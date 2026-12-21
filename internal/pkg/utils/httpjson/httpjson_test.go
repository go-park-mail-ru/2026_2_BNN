package httpjson

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mailru/easyjson"
	"github.com/mailru/easyjson/jwriter"
	"github.com/stretchr/testify/assert"
)

func TestRequestError(t *testing.T) {
	tests := []struct {
		name         string
		err          error
		expectedCode int
	}{
		{
			name:         "body too large",
			err:          &http.MaxBytesError{Limit: 10},
			expectedCode: http.StatusRequestEntityTooLarge,
		},
		{
			name:         "bad json",
			err:          errors.New("can't decode JSON body"),
			expectedCode: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			RequestError(rec, httptest.NewRequest(http.MethodPost, "/", nil), tt.err)

			assert.Equal(t, tt.expectedCode, rec.Code)
			assert.Empty(t, rec.Body.String())
		})
	}
}

func TestResponseError(t *testing.T) {
	rec := httptest.NewRecorder()

	ResponseError(rec, httptest.NewRequest(http.MethodGet, "/", nil), errors.New("db is down"))

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Empty(t, rec.Body.String())
}

type brokenJSON struct{}

func (brokenJSON) MarshalEasyJSON(w *jwriter.Writer) {
	w.Error = errors.New("broken")
}

func TestWrite(t *testing.T) {
	rec := httptest.NewRecorder()
	body := easyjson.RawMessage(`{"id":"<b>"}`)

	Write(rec, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusCreated, &body)

	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"id":"<b>"}`, rec.Body.String())
}

func TestWriteMarshalError(t *testing.T) {
	rec := httptest.NewRecorder()

	Write(rec, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusOK, brokenJSON{})

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Empty(t, rec.Body.String())
}
