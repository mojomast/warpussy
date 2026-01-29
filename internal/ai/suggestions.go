package ai

import (
	"strings"
)

// Suggestion represents an AI-generated command suggestion
type Suggestion struct {
	Command     string
	Description string
	Confidence  float64
}

// SuggestionEngine provides command suggestions
type SuggestionEngine struct {
	enabled      bool
	commonCmds   map[string]string
	contextCmds  []Suggestion
}

// NewSuggestionEngine creates a new suggestion engine
func NewSuggestionEngine() *SuggestionEngine {
	return &SuggestionEngine{
		enabled: true,
		commonCmds: map[string]string{
			"ls":      "List directory contents",
			"cd":      "Change directory",
			"pwd":     "Print working directory",
			"cat":     "Display file contents",
			"grep":    "Search text patterns",
			"find":    "Find files",
			"mkdir":   "Create directory",
			"rm":      "Remove files",
			"cp":      "Copy files",
			"mv":      "Move files",
			"chmod":   "Change file permissions",
			"chown":   "Change file ownership",
			"ps":      "List processes",
			"kill":    "Terminate processes",
			"top":     "Display system processes",
			"df":      "Disk space usage",
			"du":      "Directory space usage",
			"tar":     "Archive files",
			"gzip":    "Compress files",
			"ssh":     "Secure shell connection",
			"scp":     "Secure copy files",
			"curl":    "Transfer data from URLs",
			"wget":    "Download files",
			"git":     "Version control",
			"docker":  "Container management",
			"kubectl": "Kubernetes CLI",
			"npm":     "Node package manager",
			"yarn":    "JavaScript package manager",
			"pip":     "Python package manager",
			"go":      "Go programming language",
			"make":    "Build automation",
			"vim":     "Text editor",
			"nano":    "Simple text editor",
			"less":    "File pager",
			"head":    "Display file beginning",
			"tail":    "Display file end",
			"sort":    "Sort lines",
			"uniq":    "Filter unique lines",
			"wc":      "Word count",
			"awk":     "Text processing",
			"sed":     "Stream editor",
			"xargs":   "Build command lines",
			"echo":    "Display text",
			"env":     "Environment variables",
			"export":  "Set environment variable",
			"alias":   "Create command alias",
			"history": "Command history",
			"man":     "Manual pages",
			"which":   "Locate command",
			"whoami":  "Current user",
			"date":    "Display date/time",
			"cal":     "Calendar",
			"clear":   "Clear terminal",
		},
	}
}

// Enable enables the suggestion engine
func (se *SuggestionEngine) Enable() {
	se.enabled = true
}

// Disable disables the suggestion engine
func (se *SuggestionEngine) Disable() {
	se.enabled = false
}

// IsEnabled returns whether suggestions are enabled
func (se *SuggestionEngine) IsEnabled() bool {
	return se.enabled
}

// GetSuggestions returns suggestions based on input prefix
func (se *SuggestionEngine) GetSuggestions(input string, maxResults int) []Suggestion {
	if !se.enabled || input == "" {
		return nil
	}

	input = strings.TrimSpace(input)
	var suggestions []Suggestion

	// Check for common command matches
	lowerInput := strings.ToLower(input)
	for cmd, desc := range se.commonCmds {
		if strings.HasPrefix(cmd, lowerInput) {
			suggestions = append(suggestions, Suggestion{
				Command:     cmd,
				Description: desc,
				Confidence:  0.8,
			})
		}
	}

	// Add context-aware suggestions
	suggestions = append(suggestions, se.getContextSuggestions(input)...)

	// Limit results
	if len(suggestions) > maxResults {
		suggestions = suggestions[:maxResults]
	}

	return suggestions
}

// getContextSuggestions provides context-aware suggestions
func (se *SuggestionEngine) getContextSuggestions(input string) []Suggestion {
	var suggestions []Suggestion

	parts := strings.Fields(input)
	if len(parts) == 0 {
		return suggestions
	}

	cmd := parts[0]

	switch cmd {
	case "git":
		if len(parts) == 1 || (len(parts) == 2 && !strings.HasPrefix(parts[1], "-")) {
			suggestions = append(suggestions,
				Suggestion{Command: "git status", Description: "Show working tree status", Confidence: 0.9},
				Suggestion{Command: "git add .", Description: "Stage all changes", Confidence: 0.85},
				Suggestion{Command: "git commit -m \"\"", Description: "Commit staged changes", Confidence: 0.85},
				Suggestion{Command: "git push", Description: "Push to remote", Confidence: 0.8},
				Suggestion{Command: "git pull", Description: "Pull from remote", Confidence: 0.8},
				Suggestion{Command: "git log --oneline", Description: "Show commit history", Confidence: 0.75},
				Suggestion{Command: "git branch", Description: "List branches", Confidence: 0.75},
				Suggestion{Command: "git checkout -b", Description: "Create new branch", Confidence: 0.7},
				Suggestion{Command: "git diff", Description: "Show changes", Confidence: 0.7},
				Suggestion{Command: "git stash", Description: "Stash changes", Confidence: 0.65},
			)
		}

	case "docker":
		if len(parts) == 1 || (len(parts) == 2 && !strings.HasPrefix(parts[1], "-")) {
			suggestions = append(suggestions,
				Suggestion{Command: "docker ps", Description: "List running containers", Confidence: 0.9},
				Suggestion{Command: "docker images", Description: "List images", Confidence: 0.85},
				Suggestion{Command: "docker build -t", Description: "Build image", Confidence: 0.8},
				Suggestion{Command: "docker run -it", Description: "Run container interactively", Confidence: 0.8},
				Suggestion{Command: "docker-compose up", Description: "Start compose services", Confidence: 0.75},
				Suggestion{Command: "docker logs", Description: "View container logs", Confidence: 0.7},
				Suggestion{Command: "docker exec -it", Description: "Execute in container", Confidence: 0.7},
				Suggestion{Command: "docker stop", Description: "Stop container", Confidence: 0.65},
			)
		}

	case "npm":
		if len(parts) == 1 || (len(parts) == 2 && !strings.HasPrefix(parts[1], "-")) {
			suggestions = append(suggestions,
				Suggestion{Command: "npm install", Description: "Install dependencies", Confidence: 0.9},
				Suggestion{Command: "npm run dev", Description: "Run dev script", Confidence: 0.85},
				Suggestion{Command: "npm run build", Description: "Build project", Confidence: 0.8},
				Suggestion{Command: "npm test", Description: "Run tests", Confidence: 0.8},
				Suggestion{Command: "npm start", Description: "Start application", Confidence: 0.75},
				Suggestion{Command: "npm update", Description: "Update packages", Confidence: 0.7},
			)
		}

	case "kubectl":
		if len(parts) == 1 || (len(parts) == 2 && !strings.HasPrefix(parts[1], "-")) {
			suggestions = append(suggestions,
				Suggestion{Command: "kubectl get pods", Description: "List pods", Confidence: 0.9},
				Suggestion{Command: "kubectl get services", Description: "List services", Confidence: 0.85},
				Suggestion{Command: "kubectl logs", Description: "View pod logs", Confidence: 0.8},
				Suggestion{Command: "kubectl describe pod", Description: "Describe pod", Confidence: 0.75},
				Suggestion{Command: "kubectl apply -f", Description: "Apply config", Confidence: 0.75},
				Suggestion{Command: "kubectl exec -it", Description: "Execute in pod", Confidence: 0.7},
			)
		}

	case "go":
		if len(parts) == 1 || (len(parts) == 2 && !strings.HasPrefix(parts[1], "-")) {
			suggestions = append(suggestions,
				Suggestion{Command: "go build", Description: "Compile packages", Confidence: 0.9},
				Suggestion{Command: "go run .", Description: "Run program", Confidence: 0.85},
				Suggestion{Command: "go test ./...", Description: "Run tests", Confidence: 0.85},
				Suggestion{Command: "go mod tidy", Description: "Clean up modules", Confidence: 0.8},
				Suggestion{Command: "go mod init", Description: "Initialize module", Confidence: 0.75},
				Suggestion{Command: "go get", Description: "Download dependencies", Confidence: 0.7},
				Suggestion{Command: "go fmt ./...", Description: "Format code", Confidence: 0.7},
			)
		}
	}

	return suggestions
}

// GetCommandHelp returns help text for a command
func (se *SuggestionEngine) GetCommandHelp(command string) string {
	if desc, ok := se.commonCmds[command]; ok {
		return desc
	}
	return ""
}

// SuggestFix suggests a fix for a failed command
func (se *SuggestionEngine) SuggestFix(command string, errorOutput string) []Suggestion {
	var suggestions []Suggestion

	// Common error patterns and fixes
	errorLower := strings.ToLower(errorOutput)

	if strings.Contains(errorLower, "permission denied") {
		suggestions = append(suggestions, Suggestion{
			Command:     "sudo " + command,
			Description: "Run with elevated privileges",
			Confidence:  0.9,
		})
	}

	if strings.Contains(errorLower, "command not found") {
		parts := strings.Fields(command)
		if len(parts) > 0 {
			suggestions = append(suggestions, Suggestion{
				Command:     "which " + parts[0],
				Description: "Check if command exists",
				Confidence:  0.7,
			})
		}
	}

	if strings.Contains(errorLower, "no such file or directory") {
		suggestions = append(suggestions, Suggestion{
			Command:     "ls -la",
			Description: "List files in current directory",
			Confidence:  0.8,
		})
	}

	if strings.Contains(errorLower, "connection refused") {
		suggestions = append(suggestions, Suggestion{
			Command:     "ping -c 3 localhost",
			Description: "Check network connectivity",
			Confidence:  0.6,
		})
	}

	return suggestions
}
