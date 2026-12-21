package usecase

import (
	"bnn/internal/models"

	"github.com/samber/lo"
)

type providerConfig struct {
	info          models.AIProvider
	baseURL       string
	checkPath     string
	defaultModel  string
	keepReasoning bool
}

var providers = []providerConfig{
	{
		info:         models.AIProvider{ID: "openai", Name: "OpenAI", KeysURL: "https://platform.openai.com/api-keys"},
		baseURL:      "https://api.openai.com/v1",
		checkPath:    "models",
		defaultModel: "gpt-6-luna",
	},
	{
		info:         models.AIProvider{ID: "gemini", Name: "Google Gemini", KeysURL: "https://aistudio.google.com/apikey"},
		baseURL:      "https://generativelanguage.googleapis.com/v1beta/openai",
		checkPath:    "models",
		defaultModel: "gemini-3.8-flash",
	},
	{
		info:          models.AIProvider{ID: "deepseek", Name: "DeepSeek", KeysURL: "https://platform.deepseek.com/api_keys"},
		baseURL:       "https://api.deepseek.com",
		checkPath:     "models",
		defaultModel:  "deepseek-flash",
		keepReasoning: true,
	},
	{
		info:         models.AIProvider{ID: "openrouter", Name: "OpenRouter", KeysURL: "https://openrouter.ai/keys"},
		baseURL:      "https://openrouter.ai/api/v1",
		checkPath:    "key",
		defaultModel: "openai/gpt-6-luna",
	},
}

func findProvider(id string) (providerConfig, bool) {
	return lo.Find(providers, func(p providerConfig) bool { return p.info.ID == id })
}
