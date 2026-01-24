package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
)

// Config holds application configuration
type Config struct {
	// Firmware.ai API settings
	FirmwareAPIKey string `json:"firmware_api_key"`
	FirmwareModel  string `json:"firmware_model"`

	// Agent settings
	AgentEnabled      bool    `json:"agent_enabled"`
	AgentSystemPrompt string  `json:"agent_system_prompt"`
	AgentMaxTokens    int     `json:"agent_max_tokens"`
	AgentTemperature  float64 `json:"agent_temperature"`

	// Query history
	QueryHistory   []string `json:"query_history"`
	MaxHistorySize int      `json:"max_history_size"`
}

// Available models from firmware.ai
var AvailableModels = []struct {
	ID          string
	Name        string
	Description string
}{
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
}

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
		FirmwareAPIKey:    "",
		FirmwareModel:     "claude-sonnet-4-5",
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
	keyringUser          = "firmware_api_key"
	legacyKeyringService = "warp-ai"
)

// configPath returns the path to the config file
func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".warpussy_config.json"), nil
}

// storeAPIKeyInKeyring stores the API key in the OS keyring
// Falls back to in-memory storage if keyring unavailable
func storeAPIKeyInKeyring(apiKey string) error {
	if apiKey == "" {
		// Clear the keyring entry if key is empty
		_ = keyring.Delete(keyringService, keyringUser)
		return nil
	}

	err := keyring.Set(keyringService, keyringUser, apiKey)
	if err != nil {
		// Keyring may not be available (e.g., headless server)
		// This is not a fatal error, will fall back to config file
		return nil
	}
	return nil
}

// retrieveAPIKeyFromKeyring retrieves the API key from the OS keyring
// Returns empty string if not found or keyring unavailable
func retrieveAPIKeyFromKeyring() string {
	apiKey, err := keyring.Get(keyringService, keyringUser)
	if err != nil {
		// Keyring unavailable or key not found - this is okay
		return ""
	}
	return apiKey
}

// migrateLegacyKeyring attempts to migrate API key from old keyring service
func migrateLegacyKeyring() {
	if legacyKey, err := keyring.Get(legacyKeyringService, keyringUser); err == nil && legacyKey != "" {
		// Found legacy key, migrate to new service
		_ = keyring.Set(keyringService, keyringUser, legacyKey)
		_ = keyring.Delete(legacyKeyringService, keyringUser) // Clean up old entry
	}
}

// Load loads configuration from disk and retrieves API key from keyring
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
			// But still try to get API key from keyring
			cfg.FirmwareAPIKey = retrieveAPIKeyFromKeyring()
			return cfg, nil
		}
		return cfg, err
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return cfg, err
	}

	// Try to retrieve API key from keyring (secure storage)
	// This takes precedence over the config file
	if keyringKey := retrieveAPIKeyFromKeyring(); keyringKey != "" {
		cfg.FirmwareAPIKey = keyringKey
	}

	return cfg, nil
}

// Save saves configuration to disk and stores API key in OS keyring
func (c *Config) Save() error {
	// First, store API key in OS keyring for security
	_ = storeAPIKeyInKeyring(c.FirmwareAPIKey)

	// Now save the rest of the config (without the API key in plaintext)
	path, err := configPath()
	if err != nil {
		return err
	}

	// Make a copy of config without the API key for file storage
	configToSave := *c
	configToSave.FirmwareAPIKey = "" // Don't store API key in plaintext

	data, err := json.MarshalIndent(configToSave, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0600) // 0600 for security
}

// IsConfigured returns true if the API key is set
func (c *Config) IsConfigured() bool {
	return c.FirmwareAPIKey != ""
}

// GetModelName returns the display name for the current model
func (c *Config) GetModelName() string {
	for _, m := range AvailableModels {
		if m.ID == c.FirmwareModel {
			return m.Name
		}
	}
	return c.FirmwareModel
}

// AddToHistory adds a query to the history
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

// GetHistory returns the query history
func (c *Config) GetHistory() []string {
	// Return a copy to prevent modification of the original
	history := make([]string, len(c.QueryHistory))
	copy(history, c.QueryHistory)
	return history
}

// SearchHistory searches the query history for a pattern
func (c *Config) SearchHistory(pattern string) []string {
	var results []string
	for _, query := range c.QueryHistory {
		if strings.Contains(strings.ToLower(query), strings.ToLower(pattern)) {
			results = append(results, query)
		}
	}
	return results
}

// ClearHistory clears the query history
func (c *Config) ClearHistory() {
	c.QueryHistory = []string{}
}
