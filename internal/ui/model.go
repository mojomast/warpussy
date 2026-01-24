package ui

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"warp-clone/internal/agent"
	"warp-clone/internal/ai"
	"warp-clone/internal/config"
	"warp-clone/internal/history"
)

// Mode represents the current UI mode
type Mode int

const (
	ModeNormal Mode = iota
	ModeCommand
	ModeSearch
	ModeHelp
	ModeSettings  // Settings/API key configuration (Ctrl+S)
	ModeAIConfirm // Confirming AI suggested command
)

// Model is the main application model
type Model struct {
	width  int
	height int
	mode   Mode

	// Components
	input       *Input
	blocks      *BlockList
	history     *history.History
	suggestions *ai.SuggestionEngine

	// State
	currentDir      string
	gitBranch       string
	executing       bool
	showSuggestions bool
	suggestionList  []ai.Suggestion
	suggestionIdx   int

	// Search
	searchQuery   string
	searchResults []history.Entry
	searchIdx     int

	// Help
	showHelp bool

	// Status
	lastError string

	// Agent (inline mode)
	config       *config.Config
	agentClient  *agent.Client
	agentLoading bool
	agentError   string

	// Settings
	settingsField    int    // Current field being edited (0=API key, 1=model)
	settingsAPIKey   string // Temporary API key being edited
	settingsModelIdx int    // Index of selected model
}

// NewModel creates a new application model
func NewModel() *Model {
	dir, _ := os.Getwd()

	// Load configuration
	cfg, _ := config.Load()

	m := &Model{
		input:           NewInput(),
		blocks:          NewBlockList(),
		history:         history.NewHistory(10000),
		suggestions:     ai.NewSuggestionEngine(),
		currentDir:      dir,
		mode:            ModeNormal,
		showSuggestions: true,
		config:          cfg,
		agentClient:     agent.NewClient(cfg),
	}

	// Load history
	m.history.Load()
	m.input.SetHistory(m.history.GetCommands())

	// Get git branch
	m.updateGitBranch()

	return m
}

// commandFinishedMsg signals command completion
type commandFinishedMsg struct {
	output   string
	exitCode int
}

// tickMsg is sent for periodic updates
type tickMsg time.Time

// agentResponseMsg is sent when agent completes a request
type agentResponseMsg struct {
	response string
	err      error
}

// Init initializes the model
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		tea.EnterAltScreen,
		tea.EnableMouseCellMotion, // Enable mouse support for scrolling and selection
		m.tick(),
	)
}

func (m *Model) tick() tea.Cmd {
	return tea.Tick(time.Millisecond*100, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// Update handles messages
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.SetWidth(msg.Width - 10)

	case tea.MouseMsg:
		// Handle mouse wheel scrolling
		switch msg.Type {
		case tea.MouseWheelUp:
			m.blocks.ScrollUp(3)
			return m, nil
		case tea.MouseWheelDown:
			m.blocks.ScrollDown(3)
			return m, nil
		}

	case tea.KeyMsg:
		// Global key bindings
		switch msg.String() {
		case "ctrl+c":
			if m.executing {
				// Cancel execution (would need proper signal handling)
				m.executing = false
				return m, nil
			} else {
				return m, tea.Quit
			}

		case "ctrl+d":
			if m.input.Value() == "" {
				return m, tea.Quit
			}
			// If input not empty, fall through to mode handling

		case "ctrl+l":
			m.blocks.Clear()
			return m, nil

		case "f1", "?":
			if m.mode == ModeHelp {
				m.mode = ModeNormal
			} else {
				m.mode = ModeHelp
			}
			return m, nil

		case "ctrl+r":
			if m.mode == ModeSearch {
				m.mode = ModeNormal
			} else {
				m.mode = ModeSearch
				m.searchQuery = ""
				m.searchResults = nil
			}
			return m, nil

		case "ctrl+s", "ctrl+o":
			// ctrl+s may be captured by terminal for flow control, so also support ctrl+o
			if m.mode == ModeSettings {
				m.mode = ModeNormal
			} else {
				m.mode = ModeSettings
				m.settingsField = 0
				m.settingsAPIKey = m.config.FirmwareAPIKey
				// Find current model index
				m.settingsModelIdx = 0
				for i, model := range config.AvailableModels {
					if model.ID == m.config.FirmwareModel {
						m.settingsModelIdx = i
						break
					}
				}
			}
			return m, nil

		case "esc":
			m.mode = ModeNormal
			m.showHelp = false
			m.suggestionIdx = 0
			return m, nil

		case "ctrl+up", "ctrl+p":
			// Jump to previous block
			m.blocks.SelectPrev()
			return m, nil

		case "ctrl+down", "ctrl+n":
			// Jump to next block
			m.blocks.SelectNext()
			return m, nil
		}

		// Mode-specific handling
		switch m.mode {
		case ModeNormal:
			return m.updateNormalMode(msg)

		case ModeSearch:
			return m.updateSearchMode(msg)

		case ModeHelp:
			// Any key exits help
			m.mode = ModeNormal
			return m, nil

		case ModeAIConfirm:
			return m.updateAIConfirmMode(msg)

		case ModeSettings:
			return m.updateSettingsMode(msg)
		}

	case commandFinishedMsg:
		m.executing = false
		if block := m.blocks.CurrentBlock(); block != nil {
			block.Complete(msg.output, msg.exitCode)
		}
		m.updateGitBranch()
		return m, nil

	case tickMsg:
		// Update suggestions
		if m.showSuggestions && len(m.input.Value()) > 0 {
			m.suggestionList = m.suggestions.GetSuggestions(m.input.Value(), 5)
		} else {
			m.suggestionList = nil
		}
		cmds = append(cmds, m.tick())

	case agentResponseMsg:
		m.agentLoading = false
		// Find the AI block that's waiting for a response
		if aiBlock := m.blocks.LastAIBlock(); aiBlock != nil && aiBlock.AIResponse == "" {
			if msg.err != nil {
				aiBlock.AIResponse = "Error: " + msg.err.Error()
				aiBlock.EndTime = time.Now()
			} else {
				aiBlock.SetAIResponse(msg.response)
				// If there are suggested commands, enter confirm mode
				if len(aiBlock.AISuggestedCmds) > 0 {
					m.mode = ModeAIConfirm
				}
			}
		}
		return m, nil
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) updateNormalMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// If AI is loading, still allow typing but block execution
	if m.agentLoading && msg.Type == tea.KeyEnter {
		return m, nil
	}

	switch msg.Type {
	case tea.KeyEnter:
		return m.executeCommand()

	case tea.KeyTab:
		// Accept suggestion
		if len(m.suggestionList) > 0 && m.suggestionIdx < len(m.suggestionList) {
			m.input.SetValue(m.suggestionList[m.suggestionIdx].Command)
			m.suggestionList = nil
			m.suggestionIdx = 0
		}
		return m, nil

	case tea.KeyUp:
		if len(m.suggestionList) > 0 {
			if m.suggestionIdx > 0 {
				m.suggestionIdx--
			}
		} else {
			// Navigate blocks or history
			m.input.Update(msg)
		}
		return m, nil

	case tea.KeyDown:
		if len(m.suggestionList) > 0 {
			if m.suggestionIdx < len(m.suggestionList)-1 {
				m.suggestionIdx++
			}
		} else {
			m.input.Update(msg)
		}
		return m, nil

	case tea.KeyPgUp:
		// Scroll up a page
		m.blocks.ScrollUp(10)
		return m, nil

	case tea.KeyPgDown:
		// Scroll down a page
		m.blocks.ScrollDown(10)
		return m, nil

	case tea.KeyHome:
		// Scroll to top (if ctrl not pressed, handled by input)
		if msg.Alt {
			m.blocks.scrollOffset = 0
			return m, nil
		}
		m.input.Update(msg)
		return m, nil

	case tea.KeyEnd:
		// Scroll to bottom (if alt pressed)
		if msg.Alt {
			m.blocks.ScrollToBottom()
			return m, nil
		}
		m.input.Update(msg)
		return m, nil

	default:
		m.input.Update(msg)
		m.suggestionIdx = 0
	}

	return m, nil
}

func (m *Model) updateSearchMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEnter:
		if len(m.searchResults) > 0 && m.searchIdx < len(m.searchResults) {
			m.input.SetValue(m.searchResults[m.searchIdx].Command)
		}
		m.mode = ModeNormal
		return m, nil

	case tea.KeyUp:
		if m.searchIdx > 0 {
			m.searchIdx--
		}
		return m, nil

	case tea.KeyDown:
		if m.searchIdx < len(m.searchResults)-1 {
			m.searchIdx++
		}
		return m, nil

	case tea.KeyBackspace:
		if len(m.searchQuery) > 0 {
			m.searchQuery = m.searchQuery[:len(m.searchQuery)-1]
			m.searchResults = m.history.Search(m.searchQuery)
			m.searchIdx = 0
		}
		return m, nil

	case tea.KeyRunes:
		m.searchQuery += string(msg.Runes)
		m.searchResults = m.history.Search(m.searchQuery)
		m.searchIdx = 0
		return m, nil
	}

	return m, nil
}

// updateAIConfirmMode handles AI suggested command selection
func (m *Model) updateAIConfirmMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	aiBlock := m.blocks.LastAIBlock()
	if aiBlock == nil || len(aiBlock.AISuggestedCmds) == 0 {
		m.mode = ModeNormal
		return m, nil
	}

	switch msg.Type {
	case tea.KeyEnter:
		// Run the selected command
		selectedCmd := aiBlock.AISuggestedCmds[aiBlock.AISelectedCmd]
		m.mode = ModeNormal

		// Create a new block for the command
		m.blocks.AddBlock(selectedCmd, m.getShortDir())
		m.executing = true

		// Add to history
		m.history.Add(selectedCmd)
		m.history.Save()
		m.input.SetHistory(m.history.GetCommands())

		return m, m.runCommand(selectedCmd)

	case tea.KeyUp:
		if aiBlock.AISelectedCmd > 0 {
			aiBlock.AISelectedCmd--
		}
		return m, nil

	case tea.KeyDown:
		if aiBlock.AISelectedCmd < len(aiBlock.AISuggestedCmds)-1 {
			aiBlock.AISelectedCmd++
		}
		return m, nil

	case tea.KeyTab:
		// Copy selected command to input but don't run
		selectedCmd := aiBlock.AISuggestedCmds[aiBlock.AISelectedCmd]
		m.input.SetValue(selectedCmd)
		m.mode = ModeNormal
		return m, nil

	case tea.KeyEscape:
		m.mode = ModeNormal
		return m, nil
	}

	return m, nil
}

func (m *Model) updateSettingsMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEnter:
		// Save settings
		m.config.FirmwareAPIKey = m.settingsAPIKey
		if m.settingsModelIdx >= 0 && m.settingsModelIdx < len(config.AvailableModels) {
			m.config.FirmwareModel = config.AvailableModels[m.settingsModelIdx].ID
		}
		m.config.Save()
		m.agentClient.UpdateConfig(m.config)
		m.mode = ModeNormal
		return m, nil

	case tea.KeyTab:
		// Cycle through fields
		m.settingsField = (m.settingsField + 1) % 2
		return m, nil

	case tea.KeyUp:
		if m.settingsField == 1 {
			// Model selection
			if m.settingsModelIdx > 0 {
				m.settingsModelIdx--
			}
		}
		return m, nil

	case tea.KeyDown:
		if m.settingsField == 1 {
			// Model selection
			if m.settingsModelIdx < len(config.AvailableModels)-1 {
				m.settingsModelIdx++
			}
		}
		return m, nil

	case tea.KeyBackspace:
		if m.settingsField == 0 && len(m.settingsAPIKey) > 0 {
			m.settingsAPIKey = m.settingsAPIKey[:len(m.settingsAPIKey)-1]
		}
		return m, nil

	case tea.KeySpace:
		if m.settingsField == 0 {
			m.settingsAPIKey += " "
		}
		return m, nil

	case tea.KeyRunes:
		if m.settingsField == 0 {
			m.settingsAPIKey += string(msg.Runes)
		}
		return m, nil
	}

	return m, nil
}

func (m *Model) buildAgentContext() string {
	var context strings.Builder

	// Add current directory
	context.WriteString(fmt.Sprintf("Current directory: %s\n", m.currentDir))

	// Add git branch if available
	if m.gitBranch != "" {
		context.WriteString(fmt.Sprintf("Git branch: %s\n", m.gitBranch))
	}

	// Add recent command output if available
	if block := m.blocks.CurrentBlock(); block != nil {
		context.WriteString(fmt.Sprintf("\nLast command: %s\n", block.Command))
		if block.Output != "" {
			output := block.Output
			// Truncate if too long
			if len(output) > 1000 {
				output = output[:1000] + "\n... (truncated)"
			}
			context.WriteString(fmt.Sprintf("Output:\n%s\n", output))
		}
		if block.ExitCode != 0 {
			context.WriteString(fmt.Sprintf("Exit code: %d\n", block.ExitCode))
		}
	}

	return context.String()
}

func (m *Model) sendAgentRequest(userInput, context string) tea.Cmd {
	return func() tea.Msg {
		// Build messages
		messages := []agent.Message{
			{Role: "system", Content: m.config.AgentSystemPrompt},
		}

		// Add context
		if context != "" {
			messages = append(messages, agent.Message{
				Role:    "user",
				Content: fmt.Sprintf("Context:\n%s", context),
			})
		}

		// Add the user's query
		messages = append(messages, agent.Message{
			Role:    "user",
			Content: userInput,
		})

		resp, err := m.agentClient.Chat(messages)
		if err != nil {
			return agentResponseMsg{err: err}
		}

		return agentResponseMsg{response: resp.GetContent()}
	}
}

func (m *Model) executeCommand() (tea.Model, tea.Cmd) {
	cmdStr := strings.TrimSpace(m.input.Value())
	if cmdStr == "" {
		return m, nil
	}

	// Check if this is an AI query (starts with #)
	if strings.HasPrefix(cmdStr, "#") {
		return m.executeAIQuery(strings.TrimPrefix(cmdStr, "#"))
	}

	// Add to history
	m.history.Add(cmdStr)
	m.history.Save()
	m.input.SetHistory(m.history.GetCommands())

	// Handle built-in commands
	if handled, cmd := m.handleBuiltinCommand(cmdStr); handled {
		m.input.Reset()
		return m, cmd
	}

	// Create a new block for the command
	m.blocks.AddBlock(cmdStr, m.getShortDir())
	m.input.Reset()
	m.executing = true

	// Execute command
	return m, m.runCommand(cmdStr)
}

// executeAIQuery handles AI queries (commands starting with #)
func (m *Model) executeAIQuery(query string) (tea.Model, tea.Cmd) {
	query = strings.TrimSpace(query)
	if query == "" {
		return m, nil
	}

	// Check if configured
	if !m.config.IsConfigured() {
		// Show error in a block
		block := m.blocks.AddAIBlock(query, m.getShortDir())
		block.AIResponse = "API key not configured. Press Ctrl+O to open settings and add your firmware.ai API key.\n\nGet your API key at: https://app.firmware.ai"
		block.EndTime = time.Now()
		m.input.Reset()
		return m, nil
	}

	// Create AI block and start loading
	m.blocks.AddAIBlock(query, m.getShortDir())
	m.input.Reset()
	m.agentLoading = true

	// Build context
	context := m.buildAgentContext()

	return m, m.sendAgentRequest(query, context)
}

func (m *Model) handleBuiltinCommand(cmdStr string) (bool, tea.Cmd) {
	parts := strings.Fields(cmdStr)
	if len(parts) == 0 {
		return false, nil
	}

	switch parts[0] {
	case "cd":
		var dir string
		if len(parts) > 1 {
			dir = parts[1]
		} else {
			dir, _ = os.UserHomeDir()
		}

		// Expand ~ to home directory
		if strings.HasPrefix(dir, "~") {
			home, _ := os.UserHomeDir()
			dir = filepath.Join(home, dir[1:])
		}

		// Resolve relative paths
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(m.currentDir, dir)
		}

		if err := os.Chdir(dir); err != nil {
			m.blocks.AddBlock(cmdStr, m.getShortDir())
			if block := m.blocks.CurrentBlock(); block != nil {
				block.Complete(fmt.Sprintf("cd: %s: %v", dir, err), 1)
			}
		} else {
			m.currentDir, _ = os.Getwd()
			m.updateGitBranch()
		}
		return true, nil

	case "clear":
		m.blocks.Clear()
		return true, nil

	case "exit", "quit":
		return true, tea.Quit

	case "help":
		m.mode = ModeHelp
		return true, nil
	}

	return false, nil
}

func (m *Model) runCommand(cmdStr string) tea.Cmd {
	return func() tea.Msg {
		cmd := exec.Command("sh", "-c", cmdStr)
		cmd.Dir = m.currentDir
		cmd.Env = os.Environ()

		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		err := cmd.Run()

		output := stdout.String()
		if stderr.Len() > 0 {
			if output != "" {
				output += "\n"
			}
			output += stderr.String()
		}

		exitCode := 0
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				exitCode = exitErr.ExitCode()
			} else {
				exitCode = 1
				output = err.Error()
			}
		}

		return commandFinishedMsg{
			output:   strings.TrimSuffix(output, "\n"),
			exitCode: exitCode,
		}
	}
}

func (m *Model) updateGitBranch() {
	cmd := exec.Command("git", "branch", "--show-current")
	cmd.Dir = m.currentDir
	output, err := cmd.Output()
	if err == nil {
		m.gitBranch = strings.TrimSpace(string(output))
	} else {
		m.gitBranch = ""
	}
}

func (m *Model) getShortDir() string {
	home, _ := os.UserHomeDir()
	dir := m.currentDir
	if strings.HasPrefix(dir, home) {
		dir = "~" + dir[len(home):]
	}
	return dir
}

// View renders the UI
func (m *Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Loading..."
	}

	// Help overlay
	if m.mode == ModeHelp {
		return m.renderHelp()
	}

	// Search overlay
	if m.mode == ModeSearch {
		return m.renderSearch()
	}

	// Settings overlay
	if m.mode == ModeSettings {
		return m.renderSettings()
	}

	var sections []string

	// Header
	header := m.renderHeader()
	sections = append(sections, header)

	// Blocks area (scrollable)
	blocksHeight := m.height - 8 // Reserve space for header, input, status
	blocks := m.renderBlocks(blocksHeight)
	sections = append(sections, blocks)

	// Input area
	input := m.renderInput()
	sections = append(sections, input)

	// Suggestions
	if len(m.suggestionList) > 0 {
		suggestions := m.renderSuggestions()
		sections = append(sections, suggestions)
	}

	// Status bar
	status := m.renderStatusBar()
	sections = append(sections, status)

	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}

func (m *Model) renderHeader() string {
	title := lipgloss.NewStyle().
		Foreground(PrimaryColor).
		Bold(true).
		Render("⚡ Warp Clone")

	return HeaderStyle.Width(m.width).Render(title)
}

func (m *Model) renderBlocks(height int) string {
	content := m.blocks.Render(m.width-4, height)

	style := lipgloss.NewStyle().
		Height(height).
		MaxHeight(height).
		Width(m.width).
		Padding(1, 2)

	return style.Render(content)
}

func (m *Model) renderInput() string {
	prompt := RenderPrompt(m.getShortDir(), m.gitBranch)
	input := m.input.View()

	content := prompt + input

	if m.executing {
		spinner := lipgloss.NewStyle().Foreground(PrimaryColor).Render("⣾")
		content += " " + spinner
	}

	style := lipgloss.NewStyle().
		Background(BgLight).
		Width(m.width).
		Padding(0, 2)

	return style.Render(content)
}

func (m *Model) renderSuggestions() string {
	var items []string

	for i, s := range m.suggestionList {
		cmd := s.Command
		desc := lipgloss.NewStyle().Foreground(TextMuted).Render(" - " + s.Description)

		item := cmd + desc

		if i == m.suggestionIdx {
			item = SuggestionSelectedStyle.Render(item)
		} else {
			item = SuggestionStyle.Render(item)
		}

		items = append(items, item)
	}

	content := lipgloss.JoinVertical(lipgloss.Left, items...)

	style := lipgloss.NewStyle().
		Background(BgMedium).
		Width(m.width).
		Padding(0, 2)

	return style.Render(content)
}

func (m *Model) renderStatusBar() string {
	// Left side: mode indicator
	modeStr := "NORMAL"
	if m.executing {
		modeStr = "RUNNING"
	} else if m.agentLoading {
		modeStr = "AI THINKING"
	} else if m.mode == ModeAIConfirm {
		modeStr = "AI CONFIRM"
	}
	mode := StatusKeyStyle.Render(modeStr)

	// Right side: help hint
	help := HelpDescStyle.Render("F1:help  #:AI  Ctrl+O:settings  Ctrl+R:search")

	// Calculate spacing
	leftWidth := lipgloss.Width(mode)
	rightWidth := lipgloss.Width(help)
	spacerWidth := m.width - leftWidth - rightWidth - 4
	if spacerWidth < 0 {
		spacerWidth = 0
	}
	spacer := strings.Repeat(" ", spacerWidth)

	return StatusBarStyle.Width(m.width).Render(mode + spacer + help)
}

func (m *Model) renderHelp() string {
	title := TitleStyle.Render("⚡ Warp Clone - Help")

	bindings := []struct {
		key  string
		desc string
	}{
		{"Enter", "Execute command"},
		{"Tab", "Accept suggestion"},
		{"#<query>", "Ask AI (e.g. #how do I list files?)"},
		{"Ctrl+O", "Open Settings (API key)"},
		{"", ""},
		{"-- Scrolling --", ""},
		{"PgUp/PgDown", "Scroll up/down"},
		{"Mouse Wheel", "Scroll up/down"},
		{"Ctrl+Up/Down", "Jump to prev/next block"},
		{"Alt+Home/End", "Scroll to top/bottom"},
		{"", ""},
		{"-- Editing --", ""},
		{"Up/Down", "Navigate history"},
		{"Ctrl+A / Home", "Move to beginning of line"},
		{"Ctrl+E / End", "Move to end of line"},
		{"Ctrl+W", "Delete word backward"},
		{"Ctrl+U", "Delete to beginning of line"},
		{"Ctrl+K", "Delete to end of line"},
		{"", ""},
		{"-- Other --", ""},
		{"Ctrl+R", "Search command history"},
		{"Ctrl+L", "Clear screen"},
		{"Ctrl+C", "Cancel/Quit"},
		{"F1 / ?", "Toggle help"},
		{"Esc", "Cancel/Close"},
	}

	var rows []string
	for _, b := range bindings {
		key := HelpKeyStyle.Width(15).Render(b.key)
		desc := HelpDescStyle.Render(b.desc)
		rows = append(rows, key+" "+desc)
	}

	content := lipgloss.JoinVertical(lipgloss.Left, rows...)

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(PrimaryColor).
		Padding(1, 2).
		Width(50).
		Render(title + "\n\n" + content)

	// Center the box
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m *Model) renderSearch() string {
	title := TitleStyle.Render("🔍 Search History")

	// Search input
	searchPrompt := PromptStyle.Render("Search: ")
	searchInput := m.searchQuery
	if searchInput == "" {
		searchInput = PlaceholderStyle.Render("Type to search...")
	}
	searchLine := searchPrompt + searchInput

	// Results
	var results []string
	for i, entry := range m.searchResults {
		item := entry.Command
		if i == m.searchIdx {
			item = SuggestionSelectedStyle.Render(item)
		} else {
			item = SuggestionStyle.Render(item)
		}
		results = append(results, item)

		if i >= 10 {
			results = append(results, HelpDescStyle.Render(fmt.Sprintf("... and %d more", len(m.searchResults)-10)))
			break
		}
	}

	resultStr := "No results"
	if len(results) > 0 {
		resultStr = lipgloss.JoinVertical(lipgloss.Left, results...)
	}

	content := title + "\n\n" + searchLine + "\n\n" + resultStr

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(SecondaryColor).
		Padding(1, 2).
		Width(60).
		Render(content)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m *Model) renderSettings() string {
	title := TitleStyle.Render("⚙ Settings")
	subtitle := HelpDescStyle.Render("Configure your firmware.ai API settings")

	// API Key field
	apiKeyLabel := "API Key: "
	if m.settingsField == 0 {
		apiKeyLabel = PromptStyle.Render(apiKeyLabel)
	} else {
		apiKeyLabel = HelpDescStyle.Render(apiKeyLabel)
	}

	apiKeyValue := m.settingsAPIKey
	if apiKeyValue == "" {
		apiKeyValue = PlaceholderStyle.Render("Enter your firmware.ai API key")
	} else {
		// Mask the API key for display
		if len(apiKeyValue) > 8 {
			apiKeyValue = apiKeyValue[:4] + strings.Repeat("*", len(apiKeyValue)-8) + apiKeyValue[len(apiKeyValue)-4:]
		}
	}
	if m.settingsField == 0 {
		apiKeyValue += lipgloss.NewStyle().Reverse(true).Render(" ")
	}
	apiKeyLine := apiKeyLabel + apiKeyValue

	// Model selection
	modelLabel := "Model: "
	if m.settingsField == 1 {
		modelLabel = PromptStyle.Render(modelLabel)
	} else {
		modelLabel = HelpDescStyle.Render(modelLabel)
	}

	// Model list
	var modelItems []string
	for i, model := range config.AvailableModels {
		item := model.Name
		if i == m.settingsModelIdx {
			if m.settingsField == 1 {
				item = SuggestionSelectedStyle.Render("► " + item)
			} else {
				item = lipgloss.NewStyle().Foreground(PrimaryColor).Render("► " + item)
			}
		} else {
			item = HelpDescStyle.Render("  " + item)
		}
		modelItems = append(modelItems, item)
	}

	modelList := lipgloss.JoinVertical(lipgloss.Left, modelItems...)

	// Help line
	helpLine := HelpDescStyle.Render("Tab:switch field  Up/Down:select model  Enter:save  Esc:cancel")

	// Status
	var statusLine string
	if m.config.IsConfigured() {
		statusLine = lipgloss.NewStyle().Foreground(SuccessColor).Render("✓ API key configured")
	} else {
		statusLine = lipgloss.NewStyle().Foreground(WarningColor).Render("⚠ API key not set")
	}

	// Info about getting an API key
	infoLine := HelpDescStyle.Render("Get your API key at: https://app.firmware.ai")

	content := lipgloss.JoinVertical(lipgloss.Left,
		title,
		subtitle,
		"",
		apiKeyLine,
		"",
		modelLabel,
		modelList,
		"",
		statusLine,
		infoLine,
		"",
		helpLine,
	)

	boxWidth := 60
	if m.width < 70 {
		boxWidth = m.width - 10
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(AccentColor).
		Padding(1, 2).
		Width(boxWidth).
		Render(content)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}
