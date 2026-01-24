package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// BlockType represents the type of a command block
type BlockType int

const (
	BlockTypeCommand BlockType = iota
	BlockTypeOutput
	BlockTypeError
	BlockTypeSystem
	BlockTypeAI           // AI response block
	BlockTypeAISuggestion // AI suggested command (waiting for approval)
)

// Block represents a command block (like Warp's blocks)
type Block struct {
	ID              int
	Command         string
	Output          string
	Directory       string
	StartTime       time.Time
	EndTime         time.Time
	ExitCode        int
	Type            BlockType
	Collapsed       bool
	Selected        bool
	AIQuery         string   // Original AI query (for AI blocks)
	AIResponse      string   // AI response text
	AISuggestedCmds []string // Commands suggested by AI
	AISelectedCmd   int      // Currently selected suggested command
}

// NewBlock creates a new command block
func NewBlock(id int, command, directory string) *Block {
	return &Block{
		ID:        id,
		Command:   command,
		Directory: directory,
		StartTime: time.Now(),
		Type:      BlockTypeCommand,
	}
}

// NewAIBlock creates a new AI query block
func NewAIBlock(id int, query, directory string) *Block {
	return &Block{
		ID:              id,
		AIQuery:         query,
		Directory:       directory,
		StartTime:       time.Now(),
		Type:            BlockTypeAI,
		AISuggestedCmds: make([]string, 0),
	}
}

// Duration returns the execution duration of the block
func (b *Block) Duration() time.Duration {
	if b.EndTime.IsZero() {
		return time.Since(b.StartTime)
	}
	return b.EndTime.Sub(b.StartTime)
}

// Complete marks the block as complete
func (b *Block) Complete(output string, exitCode int) {
	b.Output = output
	b.ExitCode = exitCode
	b.EndTime = time.Now()
	if exitCode != 0 {
		b.Type = BlockTypeError
	}
}

// Render renders the block for display
func (b *Block) Render(width int, active bool) string {
	// Handle AI blocks differently
	if b.Type == BlockTypeAI {
		return b.renderAIBlock(width, active)
	}

	var sb strings.Builder

	// Header: directory + command
	header := b.renderHeader(width)
	sb.WriteString(header)
	sb.WriteString("\n")

	// Output (if not collapsed)
	if !b.Collapsed && b.Output != "" {
		output := b.renderOutput(width)
		sb.WriteString(output)
	}

	// Footer: timing + exit code
	if !b.EndTime.IsZero() {
		footer := b.renderFooter(width)
		sb.WriteString("\n")
		sb.WriteString(footer)
	}

	content := sb.String()

	// Apply block styling
	style := BlockStyle.Width(width - 4)
	if active {
		style = ActiveBlockStyle.Width(width - 4)
	}
	if b.Type == BlockTypeError {
		style = style.BorderForeground(ErrorColor)
	}

	return style.Render(content)
}

// renderAIBlock renders an AI response block
func (b *Block) renderAIBlock(width int, active bool) string {
	var sb strings.Builder

	// AI Header with query
	aiLabel := AILabelStyle.Render("🤖 AI")
	query := lipgloss.NewStyle().Foreground(TextSecondary).Italic(true).Render(" " + b.AIQuery)
	sb.WriteString(aiLabel + query)
	sb.WriteString("\n\n")

	// AI Response or loading indicator
	if b.AIResponse != "" {
		// Render the response
		responseStyle := lipgloss.NewStyle().Foreground(TextPrimary)
		sb.WriteString(responseStyle.Render(b.AIResponse))

		// If there are suggested commands, show them
		if len(b.AISuggestedCmds) > 0 {
			sb.WriteString("\n\n")
			cmdHeader := lipgloss.NewStyle().Foreground(AccentColor).Bold(true).Render("Suggested commands:")
			sb.WriteString(cmdHeader)
			sb.WriteString("\n")

			for i, cmd := range b.AISuggestedCmds {
				prefix := "  "
				cmdStyle := lipgloss.NewStyle().Foreground(TextSecondary)
				if i == b.AISelectedCmd && active {
					prefix = "► "
					cmdStyle = lipgloss.NewStyle().Foreground(PrimaryColor).Bold(true)
				}
				sb.WriteString(prefix + cmdStyle.Render(cmd) + "\n")
			}

			if active && len(b.AISuggestedCmds) > 0 {
				hint := lipgloss.NewStyle().Foreground(TextMuted).Italic(true).Render("  (Enter to run, ↑/↓ to select, Esc to dismiss)")
				sb.WriteString(hint)
			}
		}
	} else if b.EndTime.IsZero() {
		// Still loading
		loading := lipgloss.NewStyle().Foreground(PrimaryColor).Render("⣾ Thinking...")
		sb.WriteString(loading)
	}

	content := sb.String()

	// AI block styling - purple border
	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#7C3AED")).
		Padding(0, 1).
		MarginBottom(1).
		Width(width - 4)

	if active {
		style = style.BorderForeground(lipgloss.Color("#A78BFA"))
	}

	return style.Render(content)
}

// SetAIResponse sets the AI response and extracts suggested commands
func (b *Block) SetAIResponse(response string) {
	b.AIResponse = response
	b.EndTime = time.Now()
	b.AISuggestedCmds = extractCommands(response)
	b.AISelectedCmd = 0
}

// extractCommands extracts command suggestions from AI response
func extractCommands(response string) []string {
	var commands []string
	lines := strings.Split(response, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		// Look for lines starting with $ (shell prompt)
		if strings.HasPrefix(line, "$ ") {
			cmd := strings.TrimPrefix(line, "$ ")
			if cmd != "" {
				commands = append(commands, cmd)
			}
			continue
		}
		// Look for inline code blocks with single backticks that look like commands
		if strings.HasPrefix(line, "`") && strings.HasSuffix(line, "`") && strings.Count(line, "`") == 2 {
			cmd := strings.Trim(line, "`")
			// Only add if it looks like a command (no spaces at start, not too long)
			if cmd != "" && !strings.HasPrefix(cmd, " ") && len(cmd) < 100 && !strings.Contains(cmd, "\n") {
				commands = append(commands, cmd)
			}
		}
	}

	// Deduplicate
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

func (b *Block) renderHeader(width int) string {
	// Directory
	dir := DirectoryStyle.Render(b.Directory)

	// Command
	promptChar := PromptStyle.Render("❯")
	cmd := lipgloss.NewStyle().Foreground(TextPrimary).Bold(true).Render(b.Command)

	return fmt.Sprintf("%s %s %s", dir, promptChar, cmd)
}

func (b *Block) renderOutput(width int) string {
	lines := strings.Split(b.Output, "\n")
	maxLines := 50 // Limit displayed lines

	if len(lines) > maxLines {
		lines = append(lines[:maxLines], fmt.Sprintf("... (%d more lines)", len(lines)-maxLines))
	}

	output := strings.Join(lines, "\n")

	style := OutputStyle
	if b.Type == BlockTypeError {
		style = ErrorOutputStyle
	}

	return style.Render(output)
}

func (b *Block) renderFooter(width int) string {
	duration := b.Duration()
	var durationStr string
	if duration < time.Second {
		durationStr = fmt.Sprintf("%dms", duration.Milliseconds())
	} else if duration < time.Minute {
		durationStr = fmt.Sprintf("%.1fs", duration.Seconds())
	} else {
		durationStr = fmt.Sprintf("%dm %ds", int(duration.Minutes()), int(duration.Seconds())%60)
	}

	timeStyle := lipgloss.NewStyle().Foreground(TextMuted)
	exitStyle := lipgloss.NewStyle().Foreground(SuccessColor)
	if b.ExitCode != 0 {
		exitStyle = lipgloss.NewStyle().Foreground(ErrorColor)
	}

	return lipgloss.JoinHorizontal(
		lipgloss.Left,
		timeStyle.Render(fmt.Sprintf("⏱ %s", durationStr)),
		"  ",
		exitStyle.Render(fmt.Sprintf("exit %d", b.ExitCode)),
	)
}

// BlockList manages a list of blocks
type BlockList struct {
	Blocks       []*Block
	SelectedIdx  int
	nextID       int
	scrollOffset int // Line offset for scrolling
	viewHeight   int // Viewport height in lines
	totalLines   int // Total lines of content
}

// NewBlockList creates a new block list
func NewBlockList() *BlockList {
	return &BlockList{
		Blocks:      make([]*Block, 0),
		SelectedIdx: -1,
		nextID:      1,
	}
}

// AddBlock adds a new block
func (bl *BlockList) AddBlock(command, directory string) *Block {
	block := NewBlock(bl.nextID, command, directory)
	bl.Blocks = append(bl.Blocks, block)
	bl.nextID++
	bl.SelectedIdx = len(bl.Blocks) - 1
	return block
}

// AddAIBlock adds a new AI query block
func (bl *BlockList) AddAIBlock(query, directory string) *Block {
	block := NewAIBlock(bl.nextID, query, directory)
	bl.Blocks = append(bl.Blocks, block)
	bl.nextID++
	bl.SelectedIdx = len(bl.Blocks) - 1
	return block
}

// LastAIBlock returns the last AI block if it exists
func (bl *BlockList) LastAIBlock() *Block {
	for i := len(bl.Blocks) - 1; i >= 0; i-- {
		if bl.Blocks[i].Type == BlockTypeAI {
			return bl.Blocks[i]
		}
	}
	return nil
}

// CurrentBlock returns the currently selected block
func (bl *BlockList) CurrentBlock() *Block {
	if bl.SelectedIdx >= 0 && bl.SelectedIdx < len(bl.Blocks) {
		return bl.Blocks[bl.SelectedIdx]
	}
	return nil
}

// SelectPrev selects the previous block
func (bl *BlockList) SelectPrev() {
	if bl.SelectedIdx > 0 {
		bl.SelectedIdx--
	}
}

// SelectNext selects the next block
func (bl *BlockList) SelectNext() {
	if bl.SelectedIdx < len(bl.Blocks)-1 {
		bl.SelectedIdx++
	}
}

// ToggleCollapse toggles the collapse state of the current block
func (bl *BlockList) ToggleCollapse() {
	if block := bl.CurrentBlock(); block != nil {
		block.Collapsed = !block.Collapsed
	}
}

// Render renders all visible blocks with scrolling support
func (bl *BlockList) Render(width, height int) string {
	bl.viewHeight = height

	if len(bl.Blocks) == 0 {
		return lipgloss.NewStyle().
			Foreground(TextMuted).
			Italic(true).
			Render("No commands yet. Type a command to get started!\n\nTip: Type #<question> to ask AI for help")
	}

	// Render all blocks first to calculate total content
	var rendered []string
	for i, block := range bl.Blocks {
		active := i == bl.SelectedIdx
		rendered = append(rendered, block.Render(width, active))
	}

	// Join all content
	fullContent := lipgloss.JoinVertical(lipgloss.Left, rendered...)
	lines := strings.Split(fullContent, "\n")
	bl.totalLines = len(lines)

	// Ensure selected block is visible (auto-scroll)
	bl.ensureSelectedVisible(lines, height)

	// Apply scroll offset
	startLine := bl.scrollOffset
	endLine := startLine + height
	if endLine > len(lines) {
		endLine = len(lines)
	}
	if startLine > len(lines) {
		startLine = 0
		bl.scrollOffset = 0
	}

	visibleLines := lines[startLine:endLine]
	return strings.Join(visibleLines, "\n")
}

// ensureSelectedVisible adjusts scroll to keep selected block visible
func (bl *BlockList) ensureSelectedVisible(lines []string, height int) {
	if bl.SelectedIdx < 0 || len(bl.Blocks) == 0 {
		return
	}

	// Calculate approximate line position of selected block
	// This is a rough estimate - each block is roughly 4-10 lines
	linesPerBlock := bl.totalLines / len(bl.Blocks)
	if linesPerBlock < 1 {
		linesPerBlock = 1
	}

	selectedStartLine := bl.SelectedIdx * linesPerBlock
	selectedEndLine := selectedStartLine + linesPerBlock

	// If selected block is above viewport, scroll up
	if selectedStartLine < bl.scrollOffset {
		bl.scrollOffset = selectedStartLine
	}
	// If selected block is below viewport, scroll down
	if selectedEndLine > bl.scrollOffset+height {
		bl.scrollOffset = selectedEndLine - height
		if bl.scrollOffset < 0 {
			bl.scrollOffset = 0
		}
	}
}

// ScrollUp scrolls the view up by n lines
func (bl *BlockList) ScrollUp(n int) {
	bl.scrollOffset -= n
	if bl.scrollOffset < 0 {
		bl.scrollOffset = 0
	}
}

// ScrollDown scrolls the view down by n lines
func (bl *BlockList) ScrollDown(n int) {
	bl.scrollOffset += n
	maxOffset := bl.totalLines - bl.viewHeight
	if maxOffset < 0 {
		maxOffset = 0
	}
	if bl.scrollOffset > maxOffset {
		bl.scrollOffset = maxOffset
	}
}

// ScrollToBottom scrolls to the bottom
func (bl *BlockList) ScrollToBottom() {
	maxOffset := bl.totalLines - bl.viewHeight
	if maxOffset < 0 {
		maxOffset = 0
	}
	bl.scrollOffset = maxOffset
}

// Clear clears all blocks
func (bl *BlockList) Clear() {
	bl.Blocks = make([]*Block, 0)
	bl.SelectedIdx = -1
}
