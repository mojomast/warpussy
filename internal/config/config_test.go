package config

import (
	"fmt"
	"os"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg == nil {
		t.Fatal("DefaultConfig returned nil")
	}

	if cfg.FirmwareModel != "claude-sonnet-4-5" {
		t.Errorf("Expected default model to be claude-sonnet-4-5, got %s", cfg.FirmwareModel)
	}

	if cfg.AgentTemperature != 0.7 {
		t.Errorf("Expected default temperature to be 0.7, got %f", cfg.AgentTemperature)
	}

	if cfg.AgentMaxTokens != 4096 {
		t.Errorf("Expected default max tokens to be 4096, got %d", cfg.AgentMaxTokens)
	}

	if !cfg.AgentEnabled {
		t.Error("Expected agent to be enabled by default")
	}
}

func TestConfigSaveLoad(t *testing.T) {
	// Create a temporary config file
	tmpDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", originalHome)

	// Create and save a config
	cfg := DefaultConfig()
	cfg.FirmwareModel = "gpt-4o"
	cfg.AgentTemperature = 0.5
	cfg.FirmwareAPIKey = "test_key"

	err := cfg.Save()
	if err != nil {
		t.Fatalf("Failed to save config: %v", err)
	}

	// Load the config
	loadedCfg, err := Load()
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Check values (API key should be in keyring, not file)
	if loadedCfg.FirmwareModel != "gpt-4o" {
		t.Errorf("Expected model to be gpt-4o, got %s", loadedCfg.FirmwareModel)
	}

	if loadedCfg.AgentTemperature != 0.5 {
		t.Errorf("Expected temperature to be 0.5, got %f", loadedCfg.AgentTemperature)
	}
}

func TestConfigPath(t *testing.T) {
	tmpDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", originalHome)

	path, err := configPath()
	if err != nil {
		t.Fatalf("Failed to get config path: %v", err)
	}

	expectedPath := tmpDir + "/.warp_config.json"
	if path != expectedPath {
		t.Errorf("Expected config path to be %s, got %s", expectedPath, path)
	}
}

func TestIsConfigured(t *testing.T) {
	cfg := DefaultConfig()

	// Should not be configured initially
	if cfg.IsConfigured() {
		t.Error("Expected default config to not be configured")
	}

	// Set API key
	cfg.FirmwareAPIKey = "test_key"

	// Should now be configured
	if !cfg.IsConfigured() {
		t.Error("Expected config to be configured when API key is set")
	}
}

func TestGetModelName(t *testing.T) {
	cfg := DefaultConfig()

	// Test with known model
	cfg.FirmwareModel = "claude-sonnet-4-5"
	modelName := cfg.GetModelName()
	if modelName != "Claude Sonnet 4.5" {
		t.Errorf("Expected model name to be 'Claude Sonnet 4.5', got '%s'", modelName)
	}

	// Test with unknown model
	cfg.FirmwareModel = "unknown-model"
	modelName = cfg.GetModelName()
	if modelName != "unknown-model" {
		t.Errorf("Expected model name to be 'unknown-model', got '%s'", modelName)
	}
}

func TestAvailableModels(t *testing.T) {
	if len(AvailableModels) == 0 {
		t.Error("AvailableModels should not be empty")
	}

	// Check that each model has required fields
	for _, model := range AvailableModels {
		if model.ID == "" {
			t.Error("Model ID should not be empty")
		}
		if model.Name == "" {
			t.Error("Model name should not be empty")
		}
		if model.Description == "" {
			t.Error("Model description should not be empty")
		}
	}

	// Check for specific models that should exist
	expectedModels := []string{
		"claude-sonnet-4-5",
		"gpt-4o",
		"gemini-2.5-pro",
		"deepseek-chat",
	}

	for _, expectedID := range expectedModels {
		found := false
		for _, model := range AvailableModels {
			if model.ID == expectedID {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected model %s not found in AvailableModels", expectedID)
		}
	}
}

func TestDefaultSystemPrompt(t *testing.T) {
	if defaultSystemPrompt == "" {
		t.Error("Default system prompt should not be empty")
	}

	if len(defaultSystemPrompt) < 100 {
		t.Error("Default system prompt should be substantial")
	}

	// Check that it contains key phrases
	expectedPhrases := []string{
		"terminal",
		"assistant",
		"commands",
	}

	for _, phrase := range expectedPhrases {
		if !contains(defaultSystemPrompt, phrase) {
			t.Errorf("Default system prompt should contain '%s'", phrase)
		}
	}
}

func TestConfigRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", originalHome)

	// Create config with all fields set
	originalCfg := &Config{
		FirmwareAPIKey:    "test_api_key",
		FirmwareModel:     "gpt-5",
		AgentEnabled:      true,
		AgentSystemPrompt: "Custom prompt",
		AgentMaxTokens:    2048,
		AgentTemperature:  0.3,
	}

	// Save
	err := originalCfg.Save()
	if err != nil {
		t.Fatalf("Failed to save config: %v", err)
	}

	// Load
	loadedCfg, err := Load()
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Compare fields (API key will be in keyring)
	if loadedCfg.FirmwareModel != originalCfg.FirmwareModel {
		t.Errorf("Model mismatch: expected %s, got %s", originalCfg.FirmwareModel, loadedCfg.FirmwareModel)
	}

	if loadedCfg.AgentEnabled != originalCfg.AgentEnabled {
		t.Errorf("AgentEnabled mismatch: expected %v, got %v", originalCfg.AgentEnabled, loadedCfg.AgentEnabled)
	}

	if loadedCfg.AgentSystemPrompt != originalCfg.AgentSystemPrompt {
		t.Errorf("AgentSystemPrompt mismatch: expected %s, got %s", originalCfg.AgentSystemPrompt, loadedCfg.AgentSystemPrompt)
	}

	if loadedCfg.AgentMaxTokens != originalCfg.AgentMaxTokens {
		t.Errorf("AgentMaxTokens mismatch: expected %d, got %d", originalCfg.AgentMaxTokens, loadedCfg.AgentMaxTokens)
	}

	if loadedCfg.AgentTemperature != originalCfg.AgentTemperature {
		t.Errorf("AgentTemperature mismatch: expected %f, got %f", originalCfg.AgentTemperature, loadedCfg.AgentTemperature)
	}
}

func TestLoadNonExistentConfig(t *testing.T) {
	tmpDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", originalHome)

	// Try to load config that doesn't exist
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Failed to load non-existent config: %v", err)
	}

	if cfg == nil {
		t.Fatal("Loaded config should not be nil")
	}

	// Should return default config
	if cfg.FirmwareModel != "claude-sonnet-4-5" {
		t.Errorf("Expected default model, got %s", cfg.FirmwareModel)
	}
}

func TestInvalidConfigFile(t *testing.T) {
	tmpDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", originalHome)

	// Create invalid JSON config file
	configPath := tmpDir + "/.warp_config.json"
	err := os.WriteFile(configPath, []byte("invalid json"), 0600)
	if err != nil {
		t.Fatalf("Failed to create invalid config file: %v", err)
	}

	// Should return error but still provide default config
	cfg, err := Load()
	if err == nil {
		t.Error("Expected error when loading invalid JSON")
	}

	if cfg == nil {
		t.Fatal("Config should not be nil even with invalid file")
	}

	// Should still have default values
	if cfg.FirmwareModel != "claude-sonnet-4-5" {
		t.Errorf("Expected default model when config is invalid, got %s", cfg.FirmwareModel)
	}
}

// Helper function to check if string contains substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr ||
		(len(s) > len(substr) && findSubstr(s, substr)))
}

func findSubstr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func BenchmarkConfigSave(b *testing.B) {
	tmpDir := b.TempDir()
	originalHome := os.Getenv("HOME")
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", originalHome)

	cfg := DefaultConfig()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cfg.Save()
	}
}

func BenchmarkConfigLoad(b *testing.B) {
	tmpDir := b.TempDir()
	originalHome := os.Getenv("HOME")
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", originalHome)

	cfg := DefaultConfig()
	cfg.Save() // Create the config file first

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Load()
	}
}

func TestAddToHistory(t *testing.T) {
	cfg := DefaultConfig()

	// Add first query
	cfg.AddToHistory("test query 1")
	if len(cfg.QueryHistory) != 1 {
		t.Errorf("Expected 1 history item, got %d", len(cfg.QueryHistory))
	}
	if cfg.QueryHistory[0] != "test query 1" {
		t.Errorf("Expected 'test query 1', got '%s'", cfg.QueryHistory[0])
	}

	// Add second query
	cfg.AddToHistory("test query 2")
	if len(cfg.QueryHistory) != 2 {
		t.Errorf("Expected 2 history items, got %d", len(cfg.QueryHistory))
	}
	if cfg.QueryHistory[0] != "test query 2" {
		t.Errorf("Expected 'test query 2' at front, got '%s'", cfg.QueryHistory[0])
	}

	// Add duplicate query
	cfg.AddToHistory("test query 1")
	if len(cfg.QueryHistory) != 2 {
		t.Errorf("Expected still 2 history items after duplicate, got %d", len(cfg.QueryHistory))
	}
	if cfg.QueryHistory[0] != "test query 1" {
		t.Errorf("Expected 'test query 1' moved to front, got '%s'", cfg.QueryHistory[0])
	}
}

func TestHistorySizeLimit(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxHistorySize = 3

	// Add more queries than limit
	for i := 1; i <= 5; i++ {
		cfg.AddToHistory(fmt.Sprintf("query %d", i))
	}

	if len(cfg.QueryHistory) != 3 {
		t.Errorf("Expected history size to be limited to 3, got %d", len(cfg.QueryHistory))
	}

	// Check that most recent queries are kept
	if cfg.QueryHistory[0] != "query 5" {
		t.Errorf("Expected 'query 5' to be first, got '%s'", cfg.QueryHistory[0])
	}
	if cfg.QueryHistory[2] != "query 3" {
		t.Errorf("Expected 'query 3' to be last, got '%s'", cfg.QueryHistory[2])
	}
}

func TestSearchHistory(t *testing.T) {
	cfg := DefaultConfig()

	// Add test queries
	cfg.AddToHistory("how to install golang")
	cfg.AddToHistory("python web framework")
	cfg.AddToHistory("golang best practices")
	cfg.AddToHistory("javascript async await")

	// Search for "golang"
	results := cfg.SearchHistory("golang")
	if len(results) != 2 {
		t.Errorf("Expected 2 results for 'golang', got %d", len(results))
	}

	// Search for "python"
	results = cfg.SearchHistory("python")
	if len(results) != 1 {
		t.Errorf("Expected 1 result for 'python', got %d", len(results))
	}

	// Case insensitive search
	results = cfg.SearchHistory("GOLANG")
	if len(results) != 2 {
		t.Errorf("Expected 2 results for 'GOLANG' (case insensitive), got %d", len(results))
	}

	// No matches
	results = cfg.SearchHistory("nonexistent")
	if len(results) != 0 {
		t.Errorf("Expected 0 results for 'nonexistent', got %d", len(results))
	}
}

func TestClearHistory(t *testing.T) {
	cfg := DefaultConfig()

	// Add some queries
	cfg.AddToHistory("query 1")
	cfg.AddToHistory("query 2")

	if len(cfg.QueryHistory) != 2 {
		t.Errorf("Expected 2 history items, got %d", len(cfg.QueryHistory))
	}

	// Clear history
	cfg.ClearHistory()

	if len(cfg.QueryHistory) != 0 {
		t.Errorf("Expected 0 history items after clear, got %d", len(cfg.QueryHistory))
	}
}

func TestGetHistory(t *testing.T) {
	cfg := DefaultConfig()

	// Add queries
	cfg.AddToHistory("query 1")
	cfg.AddToHistory("query 2")

	history := cfg.GetHistory()

	if len(history) != 2 {
		t.Errorf("Expected 2 history items, got %d", len(history))
	}

	// Modify returned history shouldn't affect config
	history[0] = "modified"
	if cfg.QueryHistory[0] == "modified" {
		t.Error("Modifying returned history shouldn't affect original")
	}
}
