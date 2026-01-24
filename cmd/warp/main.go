package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/creack/pty"
	"golang.org/x/term"
	"warp-clone/internal/agent"
	"warp-clone/internal/config"
	ptypkg "warp-clone/internal/terminal"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to load config: %v\n", err)
	}
	agentClient := agent.NewClient(cfg)

	fmt.Println("Warp Clone - AI-Enhanced Shell")
	fmt.Println("Type #<question> to ask AI")
	fmt.Println("Type :settings or :config to configure")
	fmt.Println("")

	if !cfg.IsConfigured() {
		fmt.Println("⚠️  Warning: API key not configured. Use :settings to add your firmware.ai API key.")
		fmt.Println("")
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

			// Pass through to PTY
			p.Write([]byte{b})
		} else if b == 127 || b == 8 {
			// Backspace - remove from buffer
			if len(lineBuf) > 0 {
				lineBuf = lineBuf[:len(lineBuf)-1]
			}
			p.Write([]byte{b})
		} else if b == 3 {
			// Ctrl+C - pass through
			p.Write([]byte{b})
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
	context := fmt.Sprintf("Current directory: %s\nShell: %s\nOS: %s", cwd, os.Getenv("SHELL"), os.Getenv("OSTYPE"))

	fmt.Println("\033[35m🤖 Thinking...\033[0m")

	messages := []agent.Message{
		{Role: "system", Content: cfg.AgentSystemPrompt},
		{Role: "user", Content: "Context:\n" + context + "\n\nUser question: " + query},
	}

	// Use ChatWithTools for tool calling support
	statusCallback := func(status string) {
		fmt.Printf("\033[33m%s\033[0m\n", status)
	}

	resp, err := client.ChatWithTools(messages, statusCallback)
	if err != nil {
		fmt.Printf("\033[31mError: %s\033[0m\n", err.Error())
		// Provide helpful guidance for common errors
		if strings.Contains(err.Error(), "API key") || strings.Contains(err.Error(), "401") {
			fmt.Println("\033[33mTip: Make sure your API key is correct. Use :settings to update it.\033[0m")
		} else if strings.Contains(err.Error(), "timeout") || strings.Contains(err.Error(), "connection") {
			fmt.Println("\033[33mTip: Check your network connection and try again.\033[0m")
		}
		return
	}

	content := resp.GetContent()

	// Display AI response with purple accent
	fmt.Println("\033[35m━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\033[0m")
	fmt.Println(content)
	fmt.Println("\033[35m━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\033[0m")

	// Extract and display suggested commands
	commands := extractCommands(content)
	if len(commands) > 0 {
		fmt.Println("\033[36mSuggested commands:\033[0m")
		for idx, cmd := range commands {
			fmt.Printf("  \033[32m[%d]\033[0m %s\n", idx+1, cmd)
		}
	}
	fmt.Println()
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
