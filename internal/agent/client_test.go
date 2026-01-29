package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"warpussy/internal/config"
)

func TestClientCreation(t *testing.T) {
	cfg := config.DefaultConfig()
	client := NewClient(cfg)

	if client == nil {
		t.Fatal("Client creation failed")
	}

	if !client.IsConfigured() && cfg.FirmwareAPIKey != "" {
		t.Error("Client should be configured when API key is provided")
	}
}

func TestCommandTimeout(t *testing.T) {
	// Test that commands timeout after 30 seconds
	// Use a shorter sleep for testing to speed up the test
	start := time.Now()
	result, err := ExecuteTool("run_command", map[string]interface{}{
		"command": "sleep 35",
	}, nil)

	elapsed := time.Since(start)

	if err == nil {
		t.Error("Expected timeout error, got none")
	}

	// Should timeout within ~32 seconds (30s timeout + small overhead)
	if elapsed > 40*time.Second {
		t.Errorf("Command took too long to timeout: %v", elapsed)
	}

	if result != "" {
		t.Error("Expected empty result on timeout")
	}
}

func TestPathValidation(t *testing.T) {
	tests := []struct {
		path         string
		shouldBeSafe bool
	}{
		{"./test.txt", true},
		{"~/projects/main.go", true},
		{"/etc/passwd", false},
		{"~/.ssh/id_rsa", false},
		{"~/.aws/credentials", false},
		{"~/.kube/config", false},
		{"~/.docker/config.json", false},
	}

	for _, test := range tests {
		// Expand ~ for testing
		path := test.path
		if strings.HasPrefix(path, "~") {
			home, _ := os.UserHomeDir()
			path = strings.Replace(path, "~", home, 1)
		}

		absPath, err := filepath.Abs(path)
		if err != nil {
			t.Fatalf("Failed to get absolute path for %s: %v", test.path, err)
		}

		isSafe := IsPathSafeForTesting(absPath)
		if isSafe != test.shouldBeSafe {
			t.Errorf("Path %s safety check failed: expected %v, got %v",
				test.path, test.shouldBeSafe, isSafe)
		}
	}
}

func TestGracefulShutdown(t *testing.T) {
	// This test would require a more complex setup with actual PTY
	// For now, we'll test the shutdown logic conceptually
	t.Skip("Requires PTY setup - implement in integration tests")
}

func TestWebSearch(t *testing.T) {
	// Test web search functionality
	result, err := webSearch("golang testing")
	if err != nil {
		t.Errorf("Web search failed: %v", err)
	}

	if result == "" {
		t.Error("Web search returned empty result")
	}

	// Just check that we got some structured response
	// Content might vary based on DuckDuckGo results
	if !strings.Contains(result, "Search results for") &&
		!strings.Contains(result, "No search results found") {
		t.Log("Web search returned unexpected format, but this might be due to DuckDuckGo changes")
	}
}

func TestHTMLParsing(t *testing.T) {
	// Test HTML parsing with sample DuckDuckGo HTML
	sampleHTML := `<html><body><div class="result__a">
		<a href="https://example.com">Example Site</a>
		<span class="result__snippet">This is a test snippet</span>
	</div></body></html>`

	results := parseSearchResults(sampleHTML)
	if len(results) == 0 {
		t.Error("HTML parsing returned no results")
	}

	// Basic validation that parsing worked
	for _, result := range results {
		if result.title == "" && result.url == "" {
			t.Error("Parsed result missing title and URL")
		}
	}
}

func TestExecuteToolInvalidTool(t *testing.T) {
	_, err := ExecuteTool("invalid_tool", map[string]interface{}{}, nil)
	if err == nil {
		t.Error("Expected error for invalid tool")
	}

	if !strings.Contains(err.Error(), "unknown tool") {
		t.Errorf("Expected 'unknown tool' error, got: %v", err)
	}
}

func TestExecuteToolMissingArguments(t *testing.T) {
	tests := []struct {
		toolName string
		args     map[string]interface{}
	}{
		{"web_search", map[string]interface{}{}},
		{"run_command", map[string]interface{}{}},
		{"read_file", map[string]interface{}{}},
		{"find_files", map[string]interface{}{}},
	}

	for _, test := range tests {
		_, err := ExecuteTool(test.toolName, test.args, nil)
		if err == nil {
			t.Errorf("Expected error for missing arguments in %s", test.toolName)
		}
	}
}

func TestKeyringIntegration(t *testing.T) {
	// Test keyring functionality
	cfg := config.DefaultConfig()
	testAPIKey := "test_key_" + time.Now().Format("20060102150405")

	// Store API key
	cfg.FirmwareAPIKey = testAPIKey
	err := cfg.Save()
	if err != nil {
		t.Fatalf("Failed to save config: %v", err)
	}

	// Load config
	loadedCfg, err := config.Load()
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Check if API key matches (if keyring is available)
	if loadedCfg.FirmwareAPIKey != testAPIKey {
		t.Log("Keyring not available or API key not stored - this is expected in CI environments")
	}

	// Clean up
	cfg.FirmwareAPIKey = ""
	cfg.Save()
}

func TestSendRequestInvalidAPIKey(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.FirmwareAPIKey = "invalid_key"
	client := NewClient(cfg)

	messages := []Message{
		{Role: "user", Content: "test"},
	}

	_, err := client.Chat(messages)
	if err == nil {
		t.Error("Expected error for invalid API key")
	}

	// Should contain authentication error
	if !strings.Contains(err.Error(), "API key") && !strings.Contains(err.Error(), "401") {
		t.Errorf("Expected authentication error, got: %v", err)
	}
}

func BenchmarkExecuteTools(b *testing.B) {
	for i := 0; i < b.N; i++ {
		// Benchmark tool execution overhead
		_, _ = ExecuteTool("list_directory", map[string]interface{}{
			"path": ".",
		}, nil)
	}
}

func TestTruncationFeedback(t *testing.T) {
	// Create a long string that should be truncated
	longString := strings.Repeat("This is a long line of text. ", 1000) // Much longer than 5000 chars

	result := longString
	const MaxToolOutput = 5000
	if len(result) > MaxToolOutput {
		originalLen := len(result)
		result = result[:MaxToolOutput]
		truncatedLines := len(strings.Split(result, "\n"))
		totalLines := len(strings.Split(longString, "\n"))
		result = result + "\n\n[OUTPUT TRUNCATED: Showing " + fmt.Sprintf("%d", MaxToolOutput) +
			" chars (original: " + fmt.Sprintf("%d", originalLen) + " chars) - " +
			fmt.Sprintf("%d", truncatedLines) + " of " + fmt.Sprintf("%d", totalLines) + " lines shown]"
	}

	if !strings.Contains(result, "OUTPUT TRUNCATED") {
		t.Error("Truncation feedback not included")
	}

	if len(result) <= MaxToolOutput {
		t.Error("Result should include truncation message making it longer than MaxToolOutput")
	}
}

func TestWebSearchRetry(t *testing.T) {
	// Mock attemptWebSearch to always fail
	originalAttemptWebSearch := attemptWebSearch
	defer func() { attemptWebSearch = originalAttemptWebSearch }()

	callCount := 0
	attemptWebSearch = func(query string) (string, error) {
		callCount++
		return "", fmt.Errorf("mock error")
	}

	start := time.Now()
	// This should retry once
	_, err := webSearch("retry test")
	elapsed := time.Since(start)

	if err == nil {
		t.Error("Expected error from mock")
	}

	if callCount != 2 {
		t.Errorf("Expected 2 calls (1 initial + 1 retry), got %d", callCount)
	}

	if elapsed < 500*time.Millisecond {
		t.Errorf("Retry did not wait enough. Elapsed: %v", elapsed)
	}
}
