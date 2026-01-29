package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
)

// Provider represents an AI provider
type Provider struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	BaseURL     string `json:"base_url"`
	APIKeyField string `json:"api_key_field"`
	ModelField  string `json:"model_field"`
}

// Config holds application configuration
type Config struct {
	// Current provider selection
	CurrentProvider string `json:"current_provider"`

	// Provider API keys
	FirmwareAPIKey string `json:"firmware_api_key"`
	RequestyAPIKey string `json:"requesty_api_key"`
	ZAIAPIKey      string `json:"zai_api_key"`
	OpenAIAPIKey   string `json:"openai_api_key"`

	// Provider models (for backward compatibility)
	FirmwareModel string `json:"firmware_model"`
	RequestyModel string `json:"requesty_model"`
	ZAIModel      string `json:"zai_model"`
	OpenAIModel   string `json:"openai_model"`

	// Custom OpenAI provider settings
	CustomProviderName string `json:"custom_provider_name"`
	CustomProviderURL  string `json:"custom_provider_url"`

	// Agent settings
	AgentEnabled      bool    `json:"agent_enabled"`
	AgentSystemPrompt string  `json:"agent_system_prompt"`
	AgentMaxTokens    int     `json:"agent_max_tokens"`
	AgentTemperature  float64 `json:"agent_temperature"`

	// Query history
	QueryHistory   []string `json:"query_history"`
	MaxHistorySize int      `json:"max_history_size"`
}

// Available AI providers
var AvailableProviders = []Provider{
	{"firmware", "Firmware.ai", "https://app.firmware.ai/api/v1", "FirmwareAPIKey", "FirmwareModel"},
	{"requesty", "Requesty.ai", "https://api.requesty.ai/v1", "RequestyAPIKey", "RequestyModel"},
	{"zai", "ZAI Coding Plan", "https://api.zai.ai/v1", "ZAIAPIKey", "ZAIModel"},
	{"openai", "OpenAI Compatible", "https://api.openai.com/v1", "OpenAIAPIKey", "OpenAIModel"},
	{"custom", "Custom Provider", "", "OpenAIAPIKey", "OpenAIModel"}, // Uses OpenAI format
}

// Available models by provider
var ProviderModels = map[string][]struct {
	ID          string
	Name        string
	Description string
}{
	"firmware": {
		// Anthropic
		{"claude-sonnet-4-5", "Claude Sonnet 4.5", "Anthropic's balanced model (reasoning)"},
		{"claude-haiku-4-5", "Claude Haiku 4.5", "Anthropic's fast model"},
		{"claude-opus-4-5", "Claude Opus 4.5", "Anthropic's most capable model (reasoning)"},
		// OpenAI
		{"gpt-4o", "GPT-4o", "OpenAI's multimodal model"},
		{"gpt-5-mini", "GPT-5 Mini", "OpenAI's efficient model"},
		{"gpt-5", "GPT-5", "OpenAI's advanced model (reasoning)"},
		// Google
		{"gemini-2.5-flash", "Gemini 2.5 Flash", "Google's fast model"},
		{"gemini-2.5-pro", "Gemini 2.5 Pro", "Google's capable model"},
		// DeepSeek
		{"deepseek-chat", "DeepSeek Chat", "DeepSeek's chat model"},
		{"deepseek-reasoner", "DeepSeek Reasoner", "DeepSeek's reasoning model"},
	},
	"requesty": {
		{"gpt-4o", "GPT-4o", "Latest GPT-4o model"},
		{"gpt-4-turbo", "GPT-4 Turbo", "Fast and efficient GPT-4"},
		{"claude-3-sonnet", "Claude 3 Sonnet", "Anthropic's Claude 3"},
		{"claude-3-haiku", "Claude 3 Haiku", "Fast Claude 3 model"},
	},
	"zai": {
		{"gpt-4", "GPT-4", "Standard GPT-4 model"},
		{"gpt-4-turbo", "GPT-4 Turbo", "Faster GPT-4 variant"},
		{"claude-3-opus", "Claude 3 Opus", "Powerful Claude 3 model"},
		{"claude-3-sonnet", "Claude 3 Sonnet", "Balanced Claude 3 model"},
	},
	"openai": {
		{"gpt-4o", "GPT-4o", "OpenAI's multimodal model"},
		{"gpt-4-turbo", "GPT-4 Turbo", "Fast GPT-4 variant"},
		{"gpt-3.5-turbo", "GPT-3.5 Turbo", "Efficient model"},
	},
	"custom": {
		{"gpt-4o", "GPT-4o", "OpenAI compatible model"},
		{"gpt-4", "GPT-4", "Standard model"},
		{"claude-3-sonnet", "Claude 3 Sonnet", "Anthropic compatible"},
	},
}

// Legacy model list for backward compatibility
var AvailableModels = ProviderModels["firmware"]

const defaultSystemPrompt = `You are an expert terminal assistant integrated into a shell environment. Your role is to help users with:

1. Shell commands and scripting (bash, zsh, fish)
2. System administration and troubleshooting
3. Development workflows and tooling

Guidelines:
- Be concise but thorough
- When suggesting commands, format them clearly so they can be easily copied
- Explain what commands do, especially if they could be destructive
- Use available tools to gather information before answering when helpful
- For complex tasks, break them down into steps
- If you're unsure, say so and suggest how to find out`

// DefaultConfig returns a config with default values
func DefaultConfig() *Config {
	return &Config{
		CurrentProvider:   "firmware",
		FirmwareAPIKey:    "",
		RequestyAPIKey:    "",
		ZAIAPIKey:         "",
		OpenAIAPIKey:      "",
		FirmwareModel:     "claude-sonnet-4-5",
		RequestyModel:     "gpt-4o",
		ZAIModel:          "gpt-4",
		OpenAIModel:       "gpt-4o",
		CustomProviderURL: "",
		AgentEnabled:      true,
		AgentSystemPrompt: defaultSystemPrompt,
		AgentMaxTokens:    4096,
		AgentTemperature:  0.7,
		QueryHistory:      []string{},
		MaxHistorySize:    50,
	}
}

const (
	keyringService       = "warpussy-ai"
	keyringUser          = "api_key"
	legacyKeyringService = "warp-ai"
)

// storeAPIKeyInKeyring stores API key for specific provider in OS keyring
func storeAPIKeyInKeyring(provider, apiKey string) error {
	if apiKey == "" {
		// Clear keyring entry if key is empty
		_ = keyring.Delete(keyringService, provider+"_"+keyringUser)
		return nil
	}

	err := keyring.Set(keyringService, provider+"_"+keyringUser, apiKey)
	if err != nil {
		// Keyring may not be available (e.g., headless server)
		return nil
	}
	return nil
}

// retrieveAPIKeyFromKeyring retrieves API key for specific provider from OS keyring
func retrieveAPIKeyFromKeyring(provider string) string {
	apiKey, err := keyring.Get(keyringService, provider+"_"+keyringUser)
	if err != nil {
		return ""
	}
	return apiKey
}

// getAllAPIKeysFromKeyring retrieves all stored API keys
func getAllAPIKeysFromKeyring() map[string]string {
	keys := make(map[string]string)
	for _, provider := range []string{"firmware", "requesty", "zai", "openai", "custom"} {
		if key := retrieveAPIKeyFromKeyring(provider); key != "" {
			keys[provider] = key
		}
	}
	return keys
}

// configPath returns path to config file
func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".warpussy_config.json"), nil
}

// migrateLegacyKeyring attempts to migrate API key from old keyring service
func migrateLegacyKeyring() {
	if legacyKey, err := keyring.Get(legacyKeyringService, "firmware_api_key"); err == nil && legacyKey != "" {
		// Found legacy key, migrate to new service
		_ = keyring.Set(keyringService, "firmware_"+keyringUser, legacyKey)
		_ = keyring.Delete(legacyKeyringService, "firmware_api_key") // Clean up old entry
	}
}

// Load loads configuration from disk and retrieves API keys from keyring
func Load() (*Config, error) {
	cfg := DefaultConfig()

	// Attempt migration from old keyring service
	migrateLegacyKeyring()

	path, err := configPath()
	if err != nil {
		return cfg, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Return default config if file doesn't exist
			// But still try to get API keys from keyring
			loadKeysFromKeyring(cfg)
			return cfg, nil
		}
		return cfg, err
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return cfg, err
	}

	// Load API keys from keyring (takes precedence over config file)
	loadKeysFromKeyring(cfg)

	return cfg, nil
}

// loadKeysFromKeyring loads all available API keys from keyring into config
func loadKeysFromKeyring(cfg *Config) {
	keys := getAllAPIKeysFromKeyring()
	if keys["firmware"] != "" {
		cfg.FirmwareAPIKey = keys["firmware"]
	}
	if keys["requesty"] != "" {
		cfg.RequestyAPIKey = keys["requesty"]
	}
	if keys["zai"] != "" {
		cfg.ZAIAPIKey = keys["zai"]
	}
	if keys["openai"] != "" {
		cfg.OpenAIAPIKey = keys["openai"]
	}
}

// Save saves configuration to disk and stores API keys in OS keyring
func (c *Config) Save() error {
	// Store all API keys in keyring
	_ = storeAPIKeyInKeyring("firmware", c.FirmwareAPIKey)
	_ = storeAPIKeyInKeyring("requesty", c.RequestyAPIKey)
	_ = storeAPIKeyInKeyring("zai", c.ZAIAPIKey)
	_ = storeAPIKeyInKeyring("openai", c.OpenAIAPIKey)

	path, err := configPath()
	if err != nil {
		return err
	}

	// Make a copy of config without API keys for file storage
	configToSave := *c
	configToSave.FirmwareAPIKey = ""
	configToSave.RequestyAPIKey = ""
	configToSave.ZAIAPIKey = ""
	configToSave.OpenAIAPIKey = ""

	data, err := json.MarshalIndent(configToSave, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0600) // 0600 for security
}

// IsConfigured returns true if any API key is set
func (c *Config) IsConfigured() bool {
	switch c.CurrentProvider {
	case "firmware":
		return c.FirmwareAPIKey != ""
	case "requesty":
		return c.RequestyAPIKey != ""
	case "zai":
		return c.ZAIAPIKey != ""
	case "openai", "custom":
		return c.OpenAIAPIKey != ""
	default:
		return false
	}
}

// GetCurrentAPIKey returns the API key for the current provider
func (c *Config) GetCurrentAPIKey() string {
	switch c.CurrentProvider {
	case "firmware":
		return c.FirmwareAPIKey
	case "requesty":
		return c.RequestyAPIKey
	case "zai":
		return c.ZAIAPIKey
	case "openai", "custom":
		return c.OpenAIAPIKey
	default:
		return ""
	}
}

// GetCurrentModel returns the model for the current provider
func (c *Config) GetCurrentModel() string {
	switch c.CurrentProvider {
	case "firmware":
		return c.FirmwareModel
	case "requesty":
		return c.RequestyModel
	case "zai":
		return c.ZAIModel
	case "openai", "custom":
		return c.OpenAIModel
	default:
		return ""
	}
}

// SetCurrentProvider updates the current provider and model
func (c *Config) SetCurrentProvider(provider string) {
	c.CurrentProvider = provider
}

// GetProviderInfo returns information about the current provider
func (c *Config) GetProviderInfo() *Provider {
	for _, p := range AvailableProviders {
		if p.ID == c.CurrentProvider {
			return &p
		}
	}
	return nil
}

// GetModelName returns display name for current model
func (c *Config) GetModelName() string {
	models, exists := ProviderModels[c.CurrentProvider]
	if !exists {
		return c.GetCurrentModel()
	}

	for _, m := range models {
		if m.ID == c.GetCurrentModel() {
			return m.Name
		}
	}
	return c.GetCurrentModel()
}

// GetAvailableModelsForProvider returns available models for a specific provider
func GetAvailableModelsForProvider(provider string) []struct {
	ID          string
	Name        string
	Description string
} {
	if models, exists := ProviderModels[provider]; exists {
		return models
	}
	return []struct {
		ID          string
		Name        string
		Description string
	}{}
}

// AddToHistory adds a query to history
func (c *Config) AddToHistory(query string) {
	if query == "" {
		return
	}

	// Remove any existing occurrence
	for i, existing := range c.QueryHistory {
		if existing == query {
			c.QueryHistory = append(c.QueryHistory[:i], c.QueryHistory[i+1:]...)
			break
		}
	}

	// Add to beginning
	c.QueryHistory = append([]string{query}, c.QueryHistory...)

	// Limit size
	if len(c.QueryHistory) > c.MaxHistorySize {
		c.QueryHistory = c.QueryHistory[:c.MaxHistorySize]
	}
}

// GetHistory returns query history
func (c *Config) GetHistory() []string {
	// Return a copy to prevent modification of original
	history := make([]string, len(c.QueryHistory))
	copy(history, c.QueryHistory)
	return history
}

// SearchHistory searches the query history for a pattern
func (c *Config) SearchHistory(pattern string) []string {
	var results []string
	lowerPattern := strings.ToLower(pattern)
	for _, query := range c.QueryHistory {
		if strings.Contains(strings.ToLower(query), lowerPattern) {
			results = append(results, query)
		}
	}
	return results
}

// ClearHistory clears query history
func (c *Config) ClearHistory() {
	c.QueryHistory = []string{}
}
