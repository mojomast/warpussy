package agent

import (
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
	"warp-clone/internal/config"
)

const (
	FirmwareAPIBaseURL = "https://app.firmware.ai/api/v1"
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

// Client is the firmware.ai API client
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

// ErrorResponse represents an API error
type ErrorResponse struct {
	Error struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error"`
}

// NewClient creates a new firmware.ai client
func NewClient(cfg *config.Config) *Client {
	return &Client{
		config: cfg,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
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

// ExecuteTool executes a tool and returns the result
func ExecuteTool(name string, args map[string]interface{}, onStatus func(string)) (string, error) {
	switch name {
	case "web_search":
		query, _ := args["query"].(string)
		if query == "" {
			return "", fmt.Errorf("query is required")
		}
		if onStatus != nil {
			onStatus(fmt.Sprintf("🔍 Searching: %s", query))
		}
		return webSearch(query)

	case "run_command":
		command, _ := args["command"].(string)
		if command == "" {
			return "", fmt.Errorf("command is required")
		}
		if onStatus != nil {
			onStatus(fmt.Sprintf("⚡ Running: %s", command))
		}
		return runCommand(command)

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
			onStatus(fmt.Sprintf("📄 Reading: %s", path))
		}
		return readFile(path, maxLines)

	case "list_directory":
		path, _ := args["path"].(string)
		if path == "" {
			path = "."
		}
		if onStatus != nil {
			onStatus(fmt.Sprintf("📁 Listing: %s", path))
		}
		return listDirectory(path)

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
			onStatus(fmt.Sprintf("🔎 Finding: %s in %s", pattern, path))
		}
		return findFiles(pattern, path)

	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

// webSearch performs a web search using DuckDuckGo
func webSearch(query string) (string, error) {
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
