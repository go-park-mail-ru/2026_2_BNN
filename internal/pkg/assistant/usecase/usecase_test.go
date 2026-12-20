package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/aitools"
	"bnn/internal/pkg/assistant/mocks"
	"bnn/internal/pkg/utils/secretbox"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const testSecret = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

var testNow = time.Date(2026, time.December, 19, 12, 30, 0, 0, time.FixedZone("MSK", 3*60*60))

type testDeps struct {
	uc      *Usecase
	repo    *mocks.MockRepo
	checker *mocks.MockKeyChecker
	model   *mocks.MockChatModel
	notes   *mocks.MockNoteReader
	box     *secretbox.Box
	metrics *fakeMetrics
}

type fakeMetrics struct {
	requests []string
	tools    []string
	rounds   []int
	rejected []string
}

func (m *fakeMetrics) ObserveRequest(provider, result string, _ time.Duration) {
	m.requests = append(m.requests, provider+" "+result)
}

func (m *fakeMetrics) ObserveToolCall(tool, result string) {
	m.tools = append(m.tools, tool+" "+result)
}

func (m *fakeMetrics) ObserveRounds(rounds int) {
	m.rounds = append(m.rounds, rounds)
}

func (m *fakeMetrics) ObserveRejected(reason string) {
	m.rejected = append(m.rejected, reason)
}

func newTestUsecase(t *testing.T, tools ...aitools.Tool) testDeps {
	ctrl := gomock.NewController(t)
	box, err := secretbox.New(testSecret)
	require.NoError(t, err)

	d := testDeps{
		repo:    mocks.NewMockRepo(ctrl),
		checker: mocks.NewMockKeyChecker(ctrl),
		model:   mocks.NewMockChatModel(ctrl),
		notes:   mocks.NewMockNoteReader(ctrl),
		box:     box,
		metrics: &fakeMetrics{},
	}
	d.uc = NewUsecase(d.repo, d.checker, box, d.model, d.notes, tools, d.metrics)
	d.uc.now = func() time.Time { return testNow }
	return d
}

func TestListProviders(t *testing.T) {
	d := newTestUsecase(t)

	list, err := d.uc.ListProviders(context.Background())
	require.NoError(t, err)

	ids := make([]string, 0, len(list))
	for _, p := range list {
		assert.NotEmpty(t, p.Name)
		assert.NotEmpty(t, p.KeysURL)
		ids = append(ids, p.ID)
	}
	assert.Equal(t, []string{"openai", "gemini", "deepseek", "openrouter"}, ids)
}

func TestListConnections(t *testing.T) {
	d := newTestUsecase(t)
	userID := uuid.NewV4()
	conns := []models.AIConnection{{UserID: userID, Provider: "openai", Model: "gpt-6-luna", KeyHint: "abcd"}}

	d.repo.EXPECT().ReadConnections(gomock.Any(), userID).Return(conns, nil)

	got, err := d.uc.ListConnections(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, conns, got)
}

func TestSaveConnection(t *testing.T) {
	d := newTestUsecase(t)
	userID := uuid.NewV4()
	saved := models.AIConnection{UserID: userID, Provider: "openrouter", Model: "openai/gpt-6-luna", KeyHint: "WXYZ"}

	d.checker.EXPECT().CheckKey(gomock.Any(), "https://openrouter.ai/api/v1", "key", "sk-or-v1-WXYZ").Return(nil)
	d.repo.EXPECT().SaveConnection(gomock.Any(), saved, gomock.Any()).
		DoAndReturn(func(_ context.Context, conn models.AIConnection, encrypted []byte) (models.AIConnection, error) {
			assert.NotContains(t, string(encrypted), "sk-or-v1-WXYZ")
			plain, err := d.box.Open(encrypted, []byte(userID.String()+"/openrouter"))
			require.NoError(t, err)
			assert.Equal(t, "sk-or-v1-WXYZ", string(plain))
			return conn, nil
		})

	got, err := d.uc.SaveConnection(context.Background(), userID, "openrouter", "  sk-or-v1-WXYZ \n", " ")
	require.NoError(t, err)
	assert.Equal(t, saved, got)
}

func TestSaveConnectionCustomModel(t *testing.T) {
	d := newTestUsecase(t)
	userID := uuid.NewV4()

	d.checker.EXPECT().CheckKey(gomock.Any(), "https://api.deepseek.com", "models", "sk-12345678").Return(nil)
	d.repo.EXPECT().SaveConnection(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, conn models.AIConnection, _ []byte) (models.AIConnection, error) {
			return conn, nil
		})

	got, err := d.uc.SaveConnection(context.Background(), userID, "deepseek", "sk-12345678", "deepseek-v4-pro")
	require.NoError(t, err)
	assert.Equal(t, "deepseek-v4-pro", got.Model)
	assert.Equal(t, "5678", got.KeyHint)
}

func TestSaveConnectionErrors(t *testing.T) {
	userID := uuid.NewV4()
	errDB := errors.New("db is down")

	tests := []struct {
		name     string
		provider string
		key      string
		model    string
		prepare  func(d testDeps)
		want     error
	}{
		{name: "unknown provider", provider: "yandex", key: "sk-12345678", want: models.ErrAIProviderNotFound},
		{name: "short key", provider: "openai", key: "sk-1", want: models.ErrValidation},
		{name: "long key", provider: "openai", key: strings.Repeat("a", maxKeyLength+1), want: models.ErrValidation},
		{name: "space inside key", provider: "openai", key: "sk-1234 5678", want: models.ErrValidation},
		{name: "russian letter in key", provider: "openai", key: "sk-1234ключ", want: models.ErrValidation},
		{name: "long model", provider: "openai", key: "sk-12345678", model: strings.Repeat("m", maxModelLength+1), want: models.ErrValidation},
		{
			name: "key rejected", provider: "openai", key: "sk-12345678",
			prepare: func(d testDeps) {
				d.checker.EXPECT().CheckKey(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(models.ErrAIKeyInvalid)
			},
			want: models.ErrAIKeyInvalid,
		},
		{
			name: "db error", provider: "openai", key: "sk-12345678",
			prepare: func(d testDeps) {
				d.checker.EXPECT().CheckKey(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
				d.repo.EXPECT().SaveConnection(gomock.Any(), gomock.Any(), gomock.Any()).Return(models.AIConnection{}, errDB)
			},
			want: errDB,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestUsecase(t)
			if tt.prepare != nil {
				tt.prepare(d)
			}

			_, err := d.uc.SaveConnection(context.Background(), userID, tt.provider, tt.key, tt.model)
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestDeleteConnection(t *testing.T) {
	d := newTestUsecase(t)
	userID := uuid.NewV4()

	d.repo.EXPECT().DeleteConnection(gomock.Any(), userID, "gemini").Return(nil)
	assert.NoError(t, d.uc.DeleteConnection(context.Background(), userID, "gemini"))

	assert.ErrorIs(t, d.uc.DeleteConnection(context.Background(), userID, "yandex"), models.ErrAIProviderNotFound)
}
