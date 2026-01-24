package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"github.com/creack/pty"
	"golang.org/x/term"
	"warpussy/internal/agent"
	"warpussy/internal/config"
	ptypkg "warpussy/internal/terminal"
)

// Global query context for cancellation
var (
	queryContext context.Context
	queryCancel  context.CancelFunc
	queryMutex   sync.Mutex
)

// runInteractiveSetup guides users through first-time configuration
func runInteractiveSetup(cfg *config.Config, client *agent.Client) bool {
	fmt.Println("╔══════════════════════════════════════════════════════════════╗")
	fmt.Println("║                   🎯 First-Time Setup Wizard                 ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════╝")
	fmt.Println("")

	fmt.Println("🌐 Choose your AI provider:")
	fmt.Println("  [1] Firmware.ai - Multi-model AI (Claude, GPT, Gemini)")
	fmt.Println("  [2] Requesty.ai - Fast and affordable GPT-4 & Claude")
	fmt.Println("  [3] ZAI Coding - Specialized coding assistance")
	fmt.Println("  [4] OpenAI Compatible - Direct OpenAI API access")
	fmt.Println("  [5] Custom Provider - Your own OpenAI-compatible endpoint")
	fmt.Println("")

	reader := bufio.NewReader(os.Stdin)

	// Step 1: Choose provider first
	for {
		fmt.Print("🎯 Select provider (1-5, default=1): ")
		choice, err := reader.ReadString('\n')
		if err != nil {
			fmt.Printf("❌ Error reading input: %v\n", err)
			return false
		}

		choice = strings.TrimSpace(choice)
		if choice == "" {
			choice = "1" // Default to Firmware.ai
		}

		var providerIdx int
		if _, err := fmt.Sscanf(choice, "%d", &providerIdx); err == nil {
			if providerIdx >= 1 && providerIdx <= 5 {
				providers := []string{"firmware", "requesty", "zai", "openai", "custom"}
				cfg.SetCurrentProvider(providers[providerIdx-1])
				providerNames := []string{"Firmware.ai", "Requesty.ai", "ZAI Coding", "OpenAI Compatible", "Custom Provider"}
				fmt.Printf("✅ Selected: %s\n", providerNames[providerIdx-1])
				break
			}
		}

		fmt.Println("❌ Invalid choice. Please enter a number between 1 and 5.")
	}

	fmt.Println("")

	// Step 2: Get API Key for selected provider
	providerName := "Firmware.ai"
	if cfg.CurrentProvider == "requesty" {
		providerName = "Requesty.ai"
	} else if cfg.CurrentProvider == "zai" {
		providerName = "ZAI Coding"
	} else if cfg.CurrentProvider == "openai" || cfg.CurrentProvider == "custom" {
		providerName = "OpenAI Compatible"
	}

	for {
		fmt.Printf("🔑 Enter your %s API key (or 'skip' to continue): ", providerName)
		apiKey, err := reader.ReadString('\n')
		if err != nil {
			fmt.Printf("❌ Error reading input: %v\n", err)
			return false
		}

		apiKey = strings.TrimSpace(apiKey)

		if strings.ToLower(apiKey) == "skip" {
			fmt.Println("⏭️  Skipping API key setup. You can configure it later with :settings")
			return true
		}

		if apiKey == "" {
			fmt.Println("❌ API key cannot be empty. Please enter a valid key or type 'skip'")
			continue
		}

		// Validate API key format (basic check)
		if len(apiKey) < 10 {
			fmt.Println("⚠️  API key seems too short. Please double-check your key.")
			fmt.Print("Continue anyway? (y/N): ")
			response, _ := reader.ReadString('\n')
			if strings.ToLower(strings.TrimSpace(response)) != "y" {
				continue
			}
		}

		// Store in appropriate field
		switch cfg.CurrentProvider {
		case "firmware":
			cfg.FirmwareAPIKey = apiKey
		case "requesty":
			cfg.RequestyAPIKey = apiKey
		case "zai":
			cfg.ZAIAPIKey = apiKey
		case "openai", "custom":
			cfg.OpenAIAPIKey = apiKey
		}

		fmt.Println("✅ API key set!")
		break
	}

	fmt.Println("")

	// Step 3: Choose AI Model (if available for provider)
	providerModels := config.GetAvailableModelsForProvider(cfg.CurrentProvider)
	if len(providerModels) > 0 {
		fmt.Printf("🤖 Choose your %s model:\n", providerName)
		for i, m := range providerModels {
			marker := "  "
			if i == 0 {
				marker = "→ "
			}
			fmt.Printf("%s[%d] %s - %s\n", marker, i+1, m.Name, m.Description)
		}

		fmt.Println("")
		for {
			fmt.Printf("🎯 Select model (1-%d, default=1): ", len(providerModels))
			choice, err := reader.ReadString('\n')
			if err != nil {
				fmt.Printf("❌ Error reading input: %v\n", err)
				return false
			}

			choice = strings.TrimSpace(choice)
			if choice == "" {
				choice = "1" // Default
			}

			var modelIdx int
			if _, err := fmt.Sscanf(choice, "%d", &modelIdx); err == nil {
				if modelIdx >= 1 && modelIdx <= len(providerModels) {
					selectedModel := providerModels[modelIdx-1]
					// Store in appropriate field
					switch cfg.CurrentProvider {
					case "firmware":
						cfg.FirmwareModel = selectedModel.ID
					case "requesty":
						cfg.RequestyModel = selectedModel.ID
					case "zai":
						cfg.ZAIModel = selectedModel.ID
					case "openai", "custom":
						cfg.OpenAIModel = selectedModel.ID
					}
					fmt.Printf("✅ Selected: %s\n", selectedModel.Name)
					break
				}
			}

			fmt.Printf("❌ Invalid choice. Please enter a number between 1 and %d.\n", len(providerModels))
		}
	} else {
		fmt.Printf("🤖 Using default model for %s\n", providerName)
	}

	fmt.Println("")

	// Step 4: Save Configuration
	fmt.Println("💾 Saving configuration...")
	if err := cfg.Save(); err != nil {
		fmt.Printf("❌ Error saving configuration: %v\n", err)
		fmt.Print("Continue anyway? (y/N): ")
		response, _ := reader.ReadString('\n')
		if strings.ToLower(strings.TrimSpace(response)) != "y" {
			return false
		}
	} else {
		fmt.Println("✅ Configuration saved!")
	}

	// Update client with new config
	client.UpdateConfig(cfg)

	fmt.Println("")
	fmt.Println("🎉 Setup complete! You can now use AI features with #<question>")
	fmt.Println("")

	return true
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to load config: %v\n", err)
	}
	agentClient := agent.NewClient(cfg)

	fmt.Println("Warpussy - AI-Enhanced Shell")
	fmt.Println("Type #<question> to ask AI")
	fmt.Println("Type :settings or :config to configure")
	fmt.Println("")

	if !cfg.IsConfigured() {
		fmt.Println("🚀 Welcome to Warpussy! Let's get you set up...")
		fmt.Println("")
		if !runInteractiveSetup(cfg, agentClient) {
			fmt.Println("❌ Setup cancelled. You can configure later by typing :settings")
			fmt.Println("")
		} else {
			fmt.Println("✅ Setup complete! You're ready to use Warpussy.")
			fmt.Println("")
		}
	}

	p, err := ptypkg.NewPTY()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create PTY: %v\n", err)
		os.Exit(1)
	}
	defer p.Close()

	// Handle terminal resize signals with safety checks
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGWINCH)
	go func() {
		for range ch {
			// Only resize if PTY is still valid and we can get the window size
			if p != nil {
				if ws, err := pty.GetsizeFull(os.Stdin); err == nil {
					// Use ResizeFull to pass complete window size info including pixel dimensions
					if err := p.ResizeFull(ws); err != nil {
						fmt.Fprintf(os.Stderr, "Warning: failed to resize PTY: %v\n", err)
					}
				}
			}
		}
	}()
	// Trigger initial resize to sync terminal size
	ch <- syscall.SIGWINCH

	// Put stdin in raw mode for direct character handling
	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to set raw mode: %v\n", err)
		os.Exit(1)
	}
	defer term.Restore(int(os.Stdin.Fd()), oldState)

	// Copy PTY output to stdout with error handling and backpressure
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := p.Read(buf)
			if n > 0 {
				_, writeErr := os.Stdout.Write(buf[:n])
				if writeErr != nil {
					fmt.Fprintf(os.Stderr, "Error writing to stdout: %v\n", writeErr)
					return
				}
			}
			if err != nil {
				if err != io.EOF {
					fmt.Fprintf(os.Stderr, "Error reading from PTY: %v\n", err)
				}
				return
			}
		}
	}()

	// Buffer for collecting input lines to detect # commands
	var lineBuf []byte
	inputReader := bufio.NewReader(os.Stdin)

	for {
		b, err := inputReader.ReadByte()
		if err != nil {
			break
		}

		// Handle Enter key
		if b == '\r' || b == '\n' {
			line := string(lineBuf)
			lineBuf = nil

			// Check for AI query (# prefix)
			if strings.HasPrefix(line, "#") {
				query := strings.TrimSpace(strings.TrimPrefix(line, "#"))
				if query != "" {
					// Clear the line and move cursor
					fmt.Print("\r\n")
					handleAIQuery(query, cfg, agentClient, p, oldState)
				}
				continue
			}

			// Check for settings command
			if line == ":settings" || line == ":config" {
				fmt.Print("\r\n")
				handleSettings(cfg, agentClient, oldState)
				continue
			}

			// Check for history commands
			if line == ":history" || line == ":h" {
				fmt.Print("\r\n")
				handleHistory(cfg, oldState)
				continue
			}

			// Check for history search
			if strings.HasPrefix(line, ":search ") {
				pattern := strings.TrimSpace(strings.TrimPrefix(line, ":search "))
				fmt.Print("\r\n")
				handleHistorySearch(cfg, pattern, oldState)
				continue
			}

			// Check for clear history command
			if line == ":clear" {
				fmt.Print("\r\n")
				cfg.ClearHistory()
				cfg.Save()
				fmt.Println("\033[32m✓ History cleared.\033[0m")
				continue
			}

			// Pass through to PTY
			p.Write([]byte{b})
		} else if b == 127 || b == 8 {
			// Backspace - remove from buffer
			if len(lineBuf) > 0 {
				lineBuf = lineBuf[:len(lineBuf)-1]
			}
			p.Write([]byte{b})
		} else if b == 3 {
			// Ctrl+C - cancel query if active, otherwise pass through
			queryMutex.Lock()
			if queryCancel != nil {
				queryCancel()
				queryCancel = nil
				queryContext = nil
				queryMutex.Unlock()
				fmt.Print("\n\033[33m⚡ Cancelling query...\033[0m\n")
			} else {
				queryMutex.Unlock()
				p.Write([]byte{b})
			}
			lineBuf = nil
		} else if b == 15 {
			// Ctrl+O - open settings
			fmt.Print("\r\n")
			handleSettings(cfg, agentClient, oldState)
		} else {
			// Regular character - add to buffer and pass through
			lineBuf = append(lineBuf, b)
			p.Write([]byte{b})
		}
	}

	p.Wait()
}

func clearLine() {
	fmt.Print("\r\033[K")
}

func handleAIQuery(query string, cfg *config.Config, client *agent.Client, p *ptypkg.PTY, oldState *term.State) {
	query = strings.TrimSpace(query)
	if query == "" {
		return
	}

	if !cfg.IsConfigured() {
		fmt.Println("\033[31mError: API key not configured. Use :settings to add your firmware.ai API key.\033[0m")
		return
	}

	// Temporarily restore terminal for clean output
	term.Restore(int(os.Stdin.Fd()), oldState)
	defer term.MakeRaw(int(os.Stdin.Fd()))

	cwd, _ := os.Getwd()
	contextInfo := fmt.Sprintf("Current directory: %s\nShell: %s\nOS: %s", cwd, os.Getenv("SHELL"), os.Getenv("OSTYPE"))

	fmt.Println("\033[35m🤖 Thinking...\033[0m")

	messages := []agent.Message{
		{Role: "system", Content: cfg.AgentSystemPrompt},
		{Role: "user", Content: "Context:\n" + contextInfo + "\n\nUser question: " + query},
	}

	// Use streaming chat for better UX
	statusCallback := func(status string) {
		fmt.Printf("\033[33m%s\033[0m\n", status)
	}

	fmt.Println("\033[35m━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\033[0m")

	// Create cancellable context for this query
	queryMutex.Lock()
	queryContext, queryCancel = context.WithCancel(context.Background())
	queryMutex.Unlock()
	defer func() {
		queryMutex.Lock()
		if queryCancel != nil {
			queryCancel()
			queryCancel = nil
		}
		queryContext = nil
		queryMutex.Unlock()
	}()

	// Stream the response character by character
	var contentBuilder strings.Builder
	contentCallback := func(chunk string) {
		select {
		case <-queryContext.Done():
			return
		default:
			fmt.Print(chunk)
			contentBuilder.WriteString(chunk)
		}
	}

	resp, err := client.ChatWithToolsStreamingCancelable(messages, statusCallback, contentCallback, queryContext)
	if err != nil {
		if err == context.Canceled {
			fmt.Printf("\n\033[33mQuery cancelled by user.\033[0m\n")
		} else {
			fmt.Printf("\033[31mError: %s\033[0m\n", err.Error())
			// Provide helpful guidance for common errors
			if strings.Contains(err.Error(), "API key") || strings.Contains(err.Error(), "401") {
				fmt.Println("\033[33mTip: Make sure your API key is correct. Use :settings to update it.\033[0m")
			} else if strings.Contains(err.Error(), "timeout") || strings.Contains(err.Error(), "connection") {
				fmt.Println("\033[33mTip: Check your network connection and try again.\033[0m")
			}
		}
		fmt.Println("\033[35m━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\033[0m")
		return
	}

	content := contentBuilder.String()
	fmt.Println("\033[35m━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\033[0m")

	// Display usage info if available
	if resp != nil && resp.Usage.TotalTokens > 0 {
		fmt.Printf("\033[90mTokens used: %d (prompt: %d, completion: %d)\033[0m\n",
			resp.Usage.TotalTokens, resp.Usage.PromptTokens, resp.Usage.CompletionTokens)
	}

	// Extract and display suggested commands
	commands := extractCommands(content)
	if len(commands) > 0 {
		fmt.Println("\033[36mSuggested commands:\033[0m")
		for idx, cmd := range commands {
			fmt.Printf("  \033[32m[%d]\033[0m %s\n", idx+1, cmd)
		}
	}
	fmt.Println()

	// Add query to history
	cfg.AddToHistory(query)
	cfg.Save() // Save history
}

func handleSettings(cfg *config.Config, client *agent.Client, oldState *term.State) {
	term.Restore(int(os.Stdin.Fd()), oldState)
	defer term.MakeRaw(int(os.Stdin.Fd()))

	fmt.Println("\033[35m╔════════════════════════════════════════╗\033[0m")
	fmt.Println("\033[35m║           ⚙️  Settings                  ║\033[0m")
	fmt.Println("\033[35m╚════════════════════════════════════════╝\033[0m")
	fmt.Println()

	// Show current API Key status
	fmt.Print("\033[36mCurrent API Key: \033[0m")
	if cfg.FirmwareAPIKey != "" {
		if len(cfg.FirmwareAPIKey) > 8 {
			masked := cfg.FirmwareAPIKey[:4] + "..." + cfg.FirmwareAPIKey[len(cfg.FirmwareAPIKey)-4:]
			fmt.Println("\033[32m" + masked + "\033[0m")
		} else {
			fmt.Println("\033[32m" + cfg.FirmwareAPIKey[:min(4, len(cfg.FirmwareAPIKey))] + "...\033[0m")
		}
	} else {
		fmt.Println("\033[31m(not set)\033[0m")
	}

	fmt.Print("\033[36mCurrent Model: \033[0m")
	fmt.Println("\033[32m" + cfg.GetModelName() + "\033[0m")
	fmt.Println()

	// Show available models
	fmt.Println("\033[36mAvailable models:\033[0m")
	for idx, m := range config.AvailableModels {
		marker := "  "
		if m.ID == cfg.FirmwareModel {
			marker = "\033[32m→ \033[0m"
		}
		fmt.Printf("%s\033[33m[%d]\033[0m %s - %s\n", marker, idx+1, m.Name, m.Description)
	}
	fmt.Println()

	reader := bufio.NewReader(os.Stdin)

	// Option to change API Key
	fmt.Print("\033[36mEnter new API Key (or press Enter to keep current): \033[0m")
	apiKey, _ := reader.ReadString('\n')
	apiKey = strings.TrimSpace(apiKey)
	if apiKey != "" {
		cfg.FirmwareAPIKey = apiKey
		fmt.Println("\033[32m✓ API key updated\033[0m")
	}

	// Option to change model
	fmt.Print("\033[36mEnter model number to switch (or press Enter to keep current): \033[0m")
	modelChoice, _ := reader.ReadString('\n')
	modelChoice = strings.TrimSpace(modelChoice)
	if modelChoice != "" {
		var modelIdx int
		if _, err := fmt.Sscanf(modelChoice, "%d", &modelIdx); err == nil {
			if modelIdx >= 1 && modelIdx <= len(config.AvailableModels) {
				cfg.FirmwareModel = config.AvailableModels[modelIdx-1].ID
				fmt.Printf("\033[32m✓ Model changed to %s\033[0m\n", config.AvailableModels[modelIdx-1].Name)
			} else {
				fmt.Println("\033[31m✗ Invalid model number\033[0m")
			}
		}
	}

	// Save config
	if err := cfg.Save(); err != nil {
		fmt.Printf("\033[31mError saving config: %s\033[0m\n", err.Error())
	} else {
		fmt.Println("\033[32m✓ Settings saved!\033[0m")
	}

	client.UpdateConfig(cfg)
	fmt.Println()
}

func handleHistory(cfg *config.Config, oldState *term.State) {
	term.Restore(int(os.Stdin.Fd()), oldState)
	defer term.MakeRaw(int(os.Stdin.Fd()))

	fmt.Println("\033[35m╔════════════════════════════════════════╗\033[0m")
	fmt.Println("\033[35m║           📚 Query History              ║\033[0m")
	fmt.Println("\033[35m╚════════════════════════════════════════╝\033[0m")
	fmt.Println()

	history := cfg.GetHistory()
	if len(history) == 0 {
		fmt.Println("\033[90mNo query history yet.\033[0m")
	} else {
		fmt.Println("\033[36mRecent queries:\033[0m")
		for i, query := range history {
			if i >= 20 { // Show only last 20
				fmt.Printf("\033[90m... and %d more queries\033[0m\n", len(history)-i)
				break
			}
			fmt.Printf("  \033[33m%d.\033[0m %s\n", i+1, query)
		}
	}

	fmt.Println()
	fmt.Println("\033[36mCommands:\033[0m")
	fmt.Println("  \033[32m:search <pattern>\033[0m - Search history")
	fmt.Println("  \033[32m:clear\033[0m - Clear history")
	fmt.Println()
}

func handleHistorySearch(cfg *config.Config, pattern string, oldState *term.State) {
	term.Restore(int(os.Stdin.Fd()), oldState)
	defer term.MakeRaw(int(os.Stdin.Fd()))

	fmt.Println("\033[35m╔════════════════════════════════════════╗\033[0m")
	fmt.Printf("\033[35m║  🔍 Search Results for: %-15s ║\033[0m\n", pattern)
	fmt.Println("\033[35m╚════════════════════════════════════════╝\033[0m")
	fmt.Println()

	results := cfg.SearchHistory(pattern)
	if len(results) == 0 {
		fmt.Printf("\033[90mNo queries found matching '\033[33m%s\033[90m'.\033[0m\n", pattern)
	} else {
		fmt.Printf("\033[36mFound %d matching queries:\033[0m\n", len(results))
		for i, query := range results {
			fmt.Printf("  \033[33m%d.\033[0m %s\n", i+1, query)
		}
	}

	fmt.Println()
}

func extractCommands(content string) []string {
	var commands []string
	lines := strings.Split(content, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "$") {
			cmd := strings.TrimPrefix(line, "$ ")
			if cmd != "" {
				commands = append(commands, cmd)
			}
		}
	}

	seen := make(map[string]bool)
	unique := make([]string, 0)
	for _, cmd := range commands {
		if !seen[cmd] {
			seen[cmd] = true
			unique = append(unique, cmd)
		}
	}
	return unique
}
