package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/net/html"
	"warpussy/internal/config"
)

const (
	FirmwareAPIBaseURL = "https://app.firmware.ai/api/v1"
	RequestyAPIBaseURL = "https://api.requesty.ai/v1"
	ZAIAPIBaseURL      = "https://api.zai.ai/v1"
	OpenAIAPIBaseURL   = "https://api.openai.com/v1"
)

// Dangerous path patterns that should never be read by AI
var DangerousPaths = []string{
	"/.ssh/",
	"/.aws/",
	"/.kube/",
	"/.docker/",
	"/.gnupg/",
	"/.pgp/",
	"/.git/",
	"/etc/passwd",
	"/etc/shadow",
	"/etc/sudoers",
	"/.bash_history",
	"/.zsh_history",
	"/.psql_history",
	"/root/",
	"/.config/",
}

// Client is the AI API client supporting multiple providers
type Client struct {
	config     *config.Config
	httpClient *http.Client
}

// Message represents a chat message
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// ToolCall represents a tool call from the model
type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// Tool represents a tool definition
type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

// ToolFunction represents a function tool
type ToolFunction struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// ChatRequest represents a chat completion request
type ChatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Stream      bool      `json:"stream"`
	Temperature float64   `json:"temperature,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Tools       []Tool    `json:"tools,omitempty"`
	ToolChoice  string    `json:"tool_choice,omitempty"`
}

// ChatResponse represents a chat completion response
type ChatResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int `json:"index"`
		Message struct {
			Role      string     `json:"role"`
			Content   string     `json:"content"`
			ToolCalls []ToolCall `json:"tool_calls,omitempty"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// StreamChunk represents a single chunk in a streaming response
type StreamChunk struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			Role      string     `json:"role,omitempty"`
			Content   string     `json:"content,omitempty"`
			ToolCalls []ToolCall `json:"tool_calls,omitempty"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
}

// ErrorResponse represents an API error
type ErrorResponse struct {
	Error struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error"`
}

// NewClient creates a new AI API client
func NewClient(cfg *config.Config) *Client {
	return &Client{
		config: cfg,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// getAPIBaseURL returns the base URL for the current provider
func (c *Client) getAPIBaseURL() string {
	switch c.config.CurrentProvider {
	case "firmware":
		return FirmwareAPIBaseURL
	case "requesty":
		return RequestyAPIBaseURL
	case "zai":
		return ZAIAPIBaseURL
	case "openai", "custom":
		if c.config.CustomProviderURL != "" {
			return c.config.CustomProviderURL
		}
		return OpenAIAPIBaseURL
	default:
		return FirmwareAPIBaseURL
	}
}

// getAPIKey returns the API key for the current provider
func (c *Client) getAPIKey() string {
	return c.config.GetCurrentAPIKey()
}

// buildRequest builds an HTTP request for the current provider
func (c *Client) buildRequest(ctx context.Context, req ChatRequest) (*http.Request, error) {
	baseURL := c.getAPIBaseURL()
	apiKey := c.getAPIKey()

	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", baseURL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")

	// Set authorization header based on provider
	if c.config.CurrentProvider == "custom" && c.config.CustomProviderURL != "" {
		// Custom provider might use different auth scheme
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	} else {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	return httpReq, nil
}

// UpdateConfig updates the client configuration
func (c *Client) UpdateConfig(cfg *config.Config) {
	c.config = cfg
}

// IsConfigured returns true if the client is configured with an API key
func (c *Client) IsConfigured() bool {
	return c.config != nil && c.config.FirmwareAPIKey != ""
}

// GetTools returns the available tools for the agent
func GetTools() []Tool {
	return []Tool{
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "web_search",
				Description: "Search the web for current information. Use this when you need up-to-date information, documentation, or to find solutions to problems.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"query": map[string]interface{}{
							"type":        "string",
							"description": "The search query",
						},
					},
					"required": []string{"query"},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "run_command",
				Description: "Execute a shell command and return the output. Use this to get system information, check file contents, or run diagnostic commands.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"command": map[string]interface{}{
							"type":        "string",
							"description": "The shell command to execute",
						},
					},
					"required": []string{"command"},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "read_file",
				Description: "Read the contents of a file. Use this to examine configuration files, scripts, or any text file.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path": map[string]interface{}{
							"type":        "string",
							"description": "The path to the file to read",
						},
						"max_lines": map[string]interface{}{
							"type":        "integer",
							"description": "Maximum number of lines to read (default 100)",
						},
					},
					"required": []string{"path"},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "list_directory",
				Description: "List the contents of a directory with details.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path": map[string]interface{}{
							"type":        "string",
							"description": "The directory path to list (default: current directory)",
						},
					},
					"required": []string{},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "find_files",
				Description: "Find files matching a pattern in a directory.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"pattern": map[string]interface{}{
							"type":        "string",
							"description": "The file pattern to search for (e.g., '*.go', 'config*')",
						},
						"path": map[string]interface{}{
							"type":        "string",
							"description": "The directory to search in (default: current directory)",
						},
					},
					"required": []string{"pattern"},
				},
			},
		},
	}
}

// ExecuteTool executes a tool and returns the result with enhanced progress feedback
func ExecuteTool(name string, args map[string]interface{}, onStatus func(string)) (string, error) {
	switch name {
	case "web_search":
		query, _ := args["query"].(string)
		if query == "" {
			return "", fmt.Errorf("query is required")
		}
		if onStatus != nil {
			onStatus(fmt.Sprintf("🔍 Web search: '%s'", truncateString(query, 50)))
		}
		result, err := webSearch(query)
		if onStatus != nil {
			if err != nil {
				onStatus(fmt.Sprintf("❌ Search failed: %s", err.Error()))
			} else {
				onStatus(fmt.Sprintf("✅ Search completed"))
			}
		}
		return result, err

	case "run_command":
		command, _ := args["command"].(string)
		if command == "" {
			return "", fmt.Errorf("command is required")
		}
		if onStatus != nil {
			onStatus(fmt.Sprintf("⚡ Executing: %s", truncateString(command, 40)))
		}
		result, err := runCommand(command)
		if onStatus != nil {
			if err != nil {
				onStatus(fmt.Sprintf("❌ Command failed: %s", err.Error()))
			} else {
				onStatus(fmt.Sprintf("✅ Command completed"))
			}
		}
		return result, err

	case "read_file":
		path, _ := args["path"].(string)
		if path == "" {
			return "", fmt.Errorf("path is required")
		}
		maxLines := 100
		if ml, ok := args["max_lines"].(float64); ok {
			maxLines = int(ml)
		}
		if onStatus != nil {
			onStatus(fmt.Sprintf("📄 Reading file: %s (max %d lines)", path, maxLines))
		}
		result, err := readFile(path, maxLines)
		if onStatus != nil {
			if err != nil {
				onStatus(fmt.Sprintf("❌ Failed to read file: %s", err.Error()))
			} else {
				onStatus(fmt.Sprintf("✅ File read successfully"))
			}
		}
		return result, err

	case "list_directory":
		path, _ := args["path"].(string)
		if path == "" {
			path = "."
		}
		if onStatus != nil {
			onStatus(fmt.Sprintf("📁 Listing directory: %s", path))
		}
		result, err := listDirectory(path)
		if onStatus != nil {
			if err != nil {
				onStatus(fmt.Sprintf("❌ Failed to list directory: %s", err.Error()))
			} else {
				onStatus(fmt.Sprintf("✅ Directory listing completed"))
			}
		}
		return result, err

	case "find_files":
		pattern, _ := args["pattern"].(string)
		if pattern == "" {
			return "", fmt.Errorf("pattern is required")
		}
		path, _ := args["path"].(string)
		if path == "" {
			path = "."
		}
		if onStatus != nil {
			onStatus(fmt.Sprintf("🔎 Finding files: %s in %s", pattern, path))
		}
		result, err := findFiles(pattern, path)
		if onStatus != nil {
			if err != nil {
				onStatus(fmt.Sprintf("❌ File search failed: %s", err.Error()))
			} else {
				lines := strings.Split(strings.TrimSpace(result), "\n")
				fileCount := len(lines)
				if result == "No files found matching pattern." {
					fileCount = 0
				}
				onStatus(fmt.Sprintf("✅ Found %d files", fileCount))
			}
		}
		return result, err

	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

// truncateString truncates a string to max length with ellipsis
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return "..."
	}
	return s[:maxLen-3] + "..."
}

// webSearch performs a web search using DuckDuckGo with retries
func webSearch(query string) (string, error) {
	var lastErr error

	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-time.After(time.Second):
				// Wait before retry
			default:
				// Continue immediately for second attempt
			}
		}

		result, err := attemptWebSearch(query)
		if err == nil {
			return result, nil
		}

		lastErr = err

		// Don't retry on certain errors
		if strings.Contains(err.Error(), "timeout") && attempt == 1 {
			// Only retry once for timeout
			continue
		}

		if attempt == 0 {
			continue // Try once more
		}
	}

	return "", lastErr
}

// attemptWebSearch attempts a single web search
func attemptWebSearch(query string) (string, error) {
	// Use DuckDuckGo HTML search (no API key needed)
	searchURL := fmt.Sprintf("https://html.duckduckgo.com/html/?q=%s", url.QueryEscape(query))

	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest("GET", searchURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; WarpAgent/1.0)")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("search failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	// Parse results from HTML (simplified extraction)
	results := parseSearchResults(string(body))
	if len(results) == 0 {
		return "No search results found.", nil
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Search results for: %s\n\n", query))
	for i, r := range results {
		if i >= 5 {
			break
		}
		sb.WriteString(fmt.Sprintf("%d. %s\n   %s\n   %s\n\n", i+1, r.title, r.url, r.snippet))
	}
	return sb.String(), nil
}

type searchResult struct {
	title   string
	url     string
	snippet string
}

func parseSearchResults(htmlContent string) []searchResult {
	var results []searchResult

	// Use proper HTML parser to handle DuckDuckGo results robustly
	doc, err := html.Parse(strings.NewReader(htmlContent))
	if err != nil {
		// If parsing fails, return empty results gracefully
		return results
	}

	// Traverse the HTML tree to find search results
	var traverse func(*html.Node)
	traverse = func(n *html.Node) {
		if n == nil {
			return
		}

		// Look for result links (usually in divs with class="result__a" or similar)
		if n.Type == html.ElementNode {
			if n.Data == "a" {
				// Check if this is a search result link
				href := getAttr(n, "href")
				if href != "" && !strings.HasPrefix(href, "javascript:") && strings.Contains(href, "://") {
					// This looks like a real result URL
					title := getTextContent(n)

					// Try to find snippet nearby
					snippet := findSnippetNear(n)

					if title != "" {
						// Clean up DuckDuckGo redirect URL if present
						if strings.Contains(href, "uddg=") {
							href = cleanDuckDuckGoURL(href)
						}

						results = append(results, searchResult{
							title:   strings.TrimSpace(title),
							url:     strings.TrimSpace(href),
							snippet: strings.TrimSpace(snippet),
						})
					}
				}
			}
		}

		// Recursively traverse child nodes
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}

	traverse(doc)

	// Remove duplicates and limit to top 10 results
	seen := make(map[string]bool)
	unique := make([]searchResult, 0)
	for _, r := range results {
		if !seen[r.url] && len(unique) < 10 {
			seen[r.url] = true
			unique = append(unique, r)
		}
	}

	return unique
}

// getAttr retrieves an attribute value from an HTML node
func getAttr(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

// getTextContent extracts all text content from a node and its children
func getTextContent(n *html.Node) string {
	var text strings.Builder
	var traverse func(*html.Node)
	traverse = func(node *html.Node) {
		if node == nil {
			return
		}
		if node.Type == html.TextNode {
			text.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}
	traverse(n)
	return text.String()
}

// findSnippetNear finds a snippet text near a result link
func findSnippetNear(n *html.Node) string {
	// Look in parent and siblings for snippet-like content
	parent := n.Parent
	if parent == nil {
		return ""
	}

	var snippet strings.Builder
	for c := parent.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			if strings.Contains(getAttr(c, "class"), "snippet") {
				snippet.WriteString(getTextContent(c))
			}
		}
	}

	result := snippet.String()
	if len(result) > 200 {
		result = result[:200] + "..."
	}
	return result
}

// cleanDuckDuckGoURL extracts the real URL from DuckDuckGo's redirect
func cleanDuckDuckGoURL(u string) string {
	if idx := strings.Index(u, "uddg="); idx != -1 {
		u = u[idx+5:]
		if ampIdx := strings.Index(u, "&"); ampIdx != -1 {
			u = u[:ampIdx]
		}
		if decoded, err := url.QueryUnescape(u); err == nil {
			u = decoded
		}
	}
	return u
}

func stripTags(s string) string {
	var result strings.Builder
	inTag := false
	for _, r := range s {
		if r == '<' {
			inTag = true
		} else if r == '>' {
			inTag = false
		} else if !inTag {
			result.WriteRune(r)
		}
	}
	return strings.TrimSpace(result.String())
}

// runCommand executes a shell command with a 30-second timeout
func runCommand(command string) (string, error) {
	// Create a context with 30-second timeout to prevent hanging
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Use CommandContext instead of Command to respect the timeout
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Env = os.Environ()

	output, err := cmd.CombinedOutput()
	result := string(output)

	// Check if context deadline was exceeded (timeout occurred)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("command timed out after 30 seconds: %s", command)
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			return fmt.Sprintf("%s\n(exit code: %d)", result, exitErr.ExitCode()), nil
		}
		return "", fmt.Errorf("command failed: %w", err)
	}

	if result == "" {
		result = "(no output)"
	}

	// Truncate very long output with informative message
	const MaxToolOutput = 5000
	if len(result) > MaxToolOutput {
		originalLen := len(result)
		result = result[:MaxToolOutput]
		truncatedLines := len(strings.Split(result, "\n"))
		totalLines := len(strings.Split(string(output), "\n"))
		result = fmt.Sprintf("%s\n\n[OUTPUT TRUNCATED: Showing %d chars (original: %d chars) - %d of %d lines shown]",
			result, MaxToolOutput, originalLen, truncatedLines, totalLines)
	}

	return result, nil
}

// isPathSafe checks if a path is safe to read
// Returns false if the path is in a dangerous directory
func isPathSafe(path string) bool {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}

	// Check against dangerous paths
	for _, dangerous := range DangerousPaths {
		if strings.Contains(absPath, dangerous) {
			return false
		}
	}

	return true
}

// IsPathSafeForTesting checks if a path is safe to read (exported for testing)
func IsPathSafeForTesting(path string) bool {
	return isPathSafe(path)
}

// readFile reads a file's contents with safety validation
func readFile(path string, maxLines int) (string, error) {
	// Expand home directory
	if strings.HasPrefix(path, "~") {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, path[1:])
	}

	// Check if path is safe to read
	if !isPathSafe(path) {
		return "", fmt.Errorf("cannot read file: %s is in a protected directory (security restriction)", path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read file: %w", err)
	}

	content := string(data)
	lines := strings.Split(content, "\n")

	if len(lines) > maxLines {
		lines = lines[:maxLines]
		content = strings.Join(lines, "\n") + fmt.Sprintf("\n... (%d more lines)", len(lines)-maxLines)
	}

	return content, nil
}

// listDirectory lists a directory's contents with a 10-second timeout
func listDirectory(path string) (string, error) {
	if strings.HasPrefix(path, "~") {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, path[1:])
	}

	// Check if path is safe to list
	if !isPathSafe(path) {
		return "", fmt.Errorf("cannot list directory: %s is in a protected directory (security restriction)", path)
	}

	// Create a context with 10-second timeout for ls command
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ls", "-la", path)
	output, err := cmd.CombinedOutput()

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("ls command timed out after 10 seconds")
		}
		return "", fmt.Errorf("failed to list directory: %w", err)
	}
	return string(output), nil
}

// findFiles finds files matching a pattern with a 15-second timeout
func findFiles(pattern, path string) (string, error) {
	if strings.HasPrefix(path, "~") {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, path[1:])
	}

	// Check if path is safe to search
	if !isPathSafe(path) {
		return "", fmt.Errorf("cannot search directory: %s is in a protected directory (security restriction)", path)
	}

	// Create a context with 15-second timeout for find command
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "find", path, "-name", pattern, "-type", "f", "-maxdepth", "5")
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Check for timeout
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("find command timed out after 15 seconds")
		}
		// find returns error if no matches, but that's okay
		if len(output) == 0 {
			return "No files found matching pattern.", nil
		}
	}

	result := string(output)
	lines := strings.Split(strings.TrimSpace(result), "\n")
	if len(lines) > 50 {
		result = strings.Join(lines[:50], "\n") + fmt.Sprintf("\n... (%d more files)", len(lines)-50)
	}

	return result, nil
}

// Chat sends a chat request and returns the response
func (c *Client) Chat(messages []Message) (*ChatResponse, error) {
	if !c.IsConfigured() {
		return nil, fmt.Errorf("API key not configured")
	}

	req := ChatRequest{
		Model:       c.config.FirmwareModel,
		Messages:    messages,
		Stream:      false,
		Temperature: c.config.AgentTemperature,
		MaxTokens:   c.config.AgentMaxTokens,
	}

	return c.sendRequest(req)
}

// ChatWithTools sends a chat request with tool support
func (c *Client) ChatWithTools(messages []Message, onStatus func(string)) (*ChatResponse, error) {
	if !c.IsConfigured() {
		return nil, fmt.Errorf("API key not configured")
	}

	req := ChatRequest{
		Model:       c.config.FirmwareModel,
		Messages:    messages,
		Stream:      false,
		Temperature: c.config.AgentTemperature,
		MaxTokens:   c.config.AgentMaxTokens,
		Tools:       GetTools(),
		ToolChoice:  "auto",
	}

	// Loop to handle tool calls
	for iterations := 0; iterations < 10; iterations++ {
		resp, err := c.sendRequest(req)
		if err != nil {
			return nil, err
		}

		// Check if there are tool calls
		if len(resp.Choices) > 0 && len(resp.Choices[0].Message.ToolCalls) > 0 {
			// Add assistant message with tool calls to messages
			req.Messages = append(req.Messages, Message{
				Role:      "assistant",
				Content:   resp.Choices[0].Message.Content,
				ToolCalls: resp.Choices[0].Message.ToolCalls,
			})

			// Execute each tool call
			for _, tc := range resp.Choices[0].Message.ToolCalls {
				var args map[string]interface{}
				if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
					args = make(map[string]interface{})
				}

				result, err := ExecuteTool(tc.Function.Name, args, onStatus)
				if err != nil {
					result = fmt.Sprintf("Error: %s", err.Error())
				}

				// Add tool result to messages
				req.Messages = append(req.Messages, Message{
					Role:       "tool",
					Content:    result,
					ToolCallID: tc.ID,
				})
			}
			continue
		}

		// No tool calls, return the response
		return resp, nil
	}

	return nil, fmt.Errorf("too many tool call iterations")
}

// sendRequest sends the HTTP request to firmware.ai
func (c *Client) sendRequest(req ChatRequest) (*ChatResponse, error) {
	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequest("POST", FirmwareAPIBaseURL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.config.FirmwareAPIKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		var errResp ErrorResponse
		if err := json.Unmarshal(body, &errResp); err == nil && errResp.Error.Message != "" {
			return nil, fmt.Errorf("API error: %s", errResp.Error.Message)
		}
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var chatResp ChatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &chatResp, nil
}

// GetContent extracts the content from a chat response
func (r *ChatResponse) GetContent() string {
	if len(r.Choices) > 0 {
		return r.Choices[0].Message.Content
	}
	return ""
}

// ChatWithToolsStreaming sends a chat request with tool support and streams the response
func (c *Client) ChatWithToolsStreaming(messages []Message, onStatus func(string), onContent func(string)) (*ChatResponse, error) {
	if !c.IsConfigured() {
		return nil, fmt.Errorf("API key not configured")
	}

	req := ChatRequest{
		Model:       c.config.FirmwareModel,
		Messages:    messages,
		Stream:      true,
		Temperature: c.config.AgentTemperature,
		MaxTokens:   c.config.AgentMaxTokens,
		Tools:       GetTools(),
		ToolChoice:  "auto",
	}

	// For streaming, we need to handle tool calls differently
	// First, make a non-streaming request to check for tool calls
	nonStreamReq := req
	nonStreamReq.Stream = false

	resp, err := c.sendRequest(nonStreamReq)
	if err != nil {
		return nil, err
	}

	// If there are tool calls, execute them first
	if len(resp.Choices) > 0 && len(resp.Choices[0].Message.ToolCalls) > 0 {
		// Add assistant message with tool calls to messages
		messages = append(messages, Message{
			Role:      "assistant",
			Content:   resp.Choices[0].Message.Content,
			ToolCalls: resp.Choices[0].Message.ToolCalls,
		})

		// Execute each tool call
		for _, tc := range resp.Choices[0].Message.ToolCalls {
			var args map[string]interface{}
			if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
				args = make(map[string]interface{})
			}

			result, err := ExecuteTool(tc.Function.Name, args, onStatus)
			if err != nil {
				result = fmt.Sprintf("Error: %s", err.Error())
			}

			// Add tool result to messages
			messages = append(messages, Message{
				Role:       "tool",
				Content:    result,
				ToolCallID: tc.ID,
			})
		}

		// Now make a streaming request for the final response
		finalReq := ChatRequest{
			Model:       c.config.FirmwareModel,
			Messages:    messages,
			Stream:      true,
			Temperature: c.config.AgentTemperature,
			MaxTokens:   c.config.AgentMaxTokens,
		}

		return c.sendStreamingRequest(finalReq, onContent)
	}

	// No tool calls, stream the response directly
	return c.sendStreamingRequest(req, onContent)
}

// sendStreamingRequest handles the streaming request
func (c *Client) sendStreamingRequest(req ChatRequest, onContent func(string)) (*ChatResponse, error) {
	return c.sendStreamingRequestWithContext(context.Background(), req, onContent)
}

// sendStreamingRequestWithContext handles the streaming request with context cancellation
func (c *Client) sendStreamingRequestWithContext(ctx context.Context, req ChatRequest, onContent func(string)) (*ChatResponse, error) {
	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", FirmwareAPIBaseURL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.config.FirmwareAPIKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	// Parse streaming response
	var fullContent strings.Builder
	scanner := bufio.NewScanner(resp.Body)

	prefix := []byte("data: ")
	done := []byte("[DONE]")

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			// Continue processing
		}

		line := scanner.Bytes()
		if bytes.HasPrefix(line, prefix) {
			data := bytes.TrimPrefix(line, prefix)
			if bytes.Equal(data, done) {
				break
			}

			var chunk StreamChunk
			if err := json.Unmarshal(data, &chunk); err != nil {
				continue // Skip malformed chunks
			}

			if len(chunk.Choices) > 0 {
				content := chunk.Choices[0].Delta.Content
				if content != "" {
					fullContent.WriteString(content)
					if onContent != nil {
						onContent(content)
					}
				}
			}
		}
	}

	// Create a mock response for compatibility
	mockResp := &ChatResponse{
		ID:      "stream-" + fmt.Sprintf("%d", time.Now().Unix()),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   req.Model,
		Choices: []struct {
			Index   int `json:"index"`
			Message struct {
				Role      string     `json:"role"`
				Content   string     `json:"content"`
				ToolCalls []ToolCall `json:"tool_calls,omitempty"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{
			{
				Index: 0,
				Message: struct {
					Role      string     `json:"role"`
					Content   string     `json:"content"`
					ToolCalls []ToolCall `json:"tool_calls,omitempty"`
				}{
					Role:    "assistant",
					Content: fullContent.String(),
				},
				FinishReason: "stop",
			},
		},
	}

	return mockResp, scanner.Err()
}

// ChatWithToolsStreamingCancelable sends a chat request with tool support, streaming, and cancellation
func (c *Client) ChatWithToolsStreamingCancelable(messages []Message, onStatus func(string), onContent func(string), ctx context.Context) (*ChatResponse, error) {
	if !c.IsConfigured() {
		return nil, fmt.Errorf("API key not configured")
	}

	req := ChatRequest{
		Model:       c.config.FirmwareModel,
		Messages:    messages,
		Stream:      true,
		Temperature: c.config.AgentTemperature,
		MaxTokens:   c.config.AgentMaxTokens,
		Tools:       GetTools(),
		ToolChoice:  "auto",
	}

	// For streaming, we need to handle tool calls differently
	// First, make a non-streaming request to check for tool calls
	nonStreamReq := req
	nonStreamReq.Stream = false

	resp, err := c.sendRequestWithContext(ctx, nonStreamReq)
	if err != nil {
		return nil, err
	}

	// If there are tool calls, execute them first
	if len(resp.Choices) > 0 && len(resp.Choices[0].Message.ToolCalls) > 0 {
		// Add assistant message with tool calls to messages
		messages = append(messages, Message{
			Role:      "assistant",
			Content:   resp.Choices[0].Message.Content,
			ToolCalls: resp.Choices[0].Message.ToolCalls,
		})

		// Execute each tool call
		for _, tc := range resp.Choices[0].Message.ToolCalls {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			default:
				// Continue with tool execution
			}

			var args map[string]interface{}
			if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
				args = make(map[string]interface{})
			}

			result, err := ExecuteTool(tc.Function.Name, args, onStatus)
			if err != nil {
				result = fmt.Sprintf("Error: %s", err.Error())
			}

			// Add tool result to messages
			messages = append(messages, Message{
				Role:       "tool",
				Content:    result,
				ToolCallID: tc.ID,
			})
		}

		// Now make a streaming request for final response
		finalReq := ChatRequest{
			Model:       c.config.FirmwareModel,
			Messages:    messages,
			Stream:      true,
			Temperature: c.config.AgentTemperature,
			MaxTokens:   c.config.AgentMaxTokens,
		}

		return c.sendStreamingRequestWithContext(ctx, finalReq, onContent)
	}

	// No tool calls, stream response directly
	return c.sendStreamingRequestWithContext(ctx, req, onContent)
}

// sendRequestWithContext sends HTTP request with context support and exponential backoff
func (c *Client) sendRequestWithContext(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	var lastErr error

	// Retry logic with exponential backoff
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			// Calculate backoff delay: 1s, 2s, 4s
			backoffDuration := time.Duration(1<<uint(attempt-1)) * time.Second
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoffDuration):
				// Continue with retry
			}
		}

		resp, err := c.attemptRequest(ctx, req)
		if err == nil {
			return resp, nil
		}

		lastErr = err

		// Don't retry on certain errors
		if isNonRetryableError(err) {
			break
		}

		// Log retry attempt (could be enhanced with proper logging)
		if attempt < 2 {
			// Silent retry for better UX
			continue
		}
	}

	return nil, lastErr
}

// attemptRequest makes a single API request attempt
func (c *Client) attemptRequest(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	httpReq, err := c.buildRequest(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to build request: %w", err)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		var errResp ErrorResponse
		if err := json.Unmarshal(body, &errResp); err == nil && errResp.Error.Message != "" {
			return nil, fmt.Errorf("API error: %s", errResp.Error.Message)
		}
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var chatResp ChatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &chatResp, nil
}

// isNonRetryableError checks if an error should not be retried
func isNonRetryableError(err error) bool {
	errorStr := err.Error()

	// Don't retry on authentication errors
	if strings.Contains(errorStr, "API key") ||
		strings.Contains(errorStr, "401") ||
		strings.Contains(errorStr, "403") {
		return true
	}

	// Don't retry on bad request errors
	if strings.Contains(errorStr, "400") ||
		strings.Contains(errorStr, "invalid") {
		return true
	}

	// Don't retry on context cancellation
	if strings.Contains(errorStr, "context canceled") {
		return true
	}

	return false
}
