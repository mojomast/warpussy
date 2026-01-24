package ui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/bubbles/cursor"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Input is a custom input component with vim-like editing
type Input struct {
	value       []rune
	cursor      int
	width       int
	placeholder string
	focused     bool
	cursorMode  cursor.Mode

	// Selection
	selectionStart int
	selectionEnd   int
	selecting      bool

	// History navigation
	historyIndex int
	history      []string
}

// NewInput creates a new input component
func NewInput() *Input {
	return &Input{
		value:        make([]rune, 0),
		cursor:       0,
		placeholder:  "Type a command...",
		focused:      true,
		cursorMode:   cursor.CursorBlink,
		historyIndex: -1,
		history:      make([]string, 0),
	}
}

// SetWidth sets the width of the input
func (i *Input) SetWidth(width int) {
	i.width = width
}

// SetPlaceholder sets the placeholder text
func (i *Input) SetPlaceholder(placeholder string) {
	i.placeholder = placeholder
}

// Focus focuses the input
func (i *Input) Focus() {
	i.focused = true
}

// Blur unfocuses the input
func (i *Input) Blur() {
	i.focused = false
}

// Focused returns whether the input is focused
func (i *Input) Focused() bool {
	return i.focused
}

// Value returns the current value
func (i *Input) Value() string {
	return string(i.value)
}

// SetValue sets the value
func (i *Input) SetValue(s string) {
	i.value = []rune(s)
	i.cursor = len(i.value)
}

// Reset resets the input
func (i *Input) Reset() {
	i.value = make([]rune, 0)
	i.cursor = 0
	i.historyIndex = -1
}

// SetHistory sets the command history
func (i *Input) SetHistory(history []string) {
	i.history = history
	i.historyIndex = -1
}

// Update handles input events
func (i *Input) Update(msg tea.Msg) (*Input, tea.Cmd) {
	if !i.focused {
		return i, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyRunes:
			i.insertRunes(msg.Runes)

		case tea.KeySpace:
			i.insertRunes([]rune{' '})

		case tea.KeyBackspace:
			i.deleteBackward()

		case tea.KeyDelete:
			i.deleteForward()

		case tea.KeyLeft:
			if msg.Alt {
				i.moveWordBackward()
			} else {
				i.moveCursorLeft()
			}

		case tea.KeyRight:
			if msg.Alt {
				i.moveWordForward()
			} else {
				i.moveCursorRight()
			}

		case tea.KeyHome, tea.KeyCtrlA:
			i.cursor = 0

		case tea.KeyEnd, tea.KeyCtrlE:
			i.cursor = len(i.value)

		case tea.KeyCtrlU:
			// Delete from cursor to beginning
			i.value = i.value[i.cursor:]
			i.cursor = 0

		case tea.KeyCtrlK:
			// Delete from cursor to end
			i.value = i.value[:i.cursor]

		case tea.KeyCtrlW:
			// Delete word backward
			i.deleteWordBackward()

		case tea.KeyUp:
			// History previous
			i.historyPrev()

		case tea.KeyDown:
			// History next
			i.historyNext()
		}
	}

	return i, nil
}

func (i *Input) insertRunes(runes []rune) {
	// Insert runes at cursor position
	newValue := make([]rune, len(i.value)+len(runes))
	copy(newValue, i.value[:i.cursor])
	copy(newValue[i.cursor:], runes)
	copy(newValue[i.cursor+len(runes):], i.value[i.cursor:])
	i.value = newValue
	i.cursor += len(runes)
}

func (i *Input) deleteBackward() {
	if i.cursor > 0 {
		i.value = append(i.value[:i.cursor-1], i.value[i.cursor:]...)
		i.cursor--
	}
}

func (i *Input) deleteForward() {
	if i.cursor < len(i.value) {
		i.value = append(i.value[:i.cursor], i.value[i.cursor+1:]...)
	}
}

func (i *Input) moveCursorLeft() {
	if i.cursor > 0 {
		i.cursor--
	}
}

func (i *Input) moveCursorRight() {
	if i.cursor < len(i.value) {
		i.cursor++
	}
}

func (i *Input) moveWordBackward() {
	if i.cursor == 0 {
		return
	}

	// Skip any spaces
	for i.cursor > 0 && unicode.IsSpace(i.value[i.cursor-1]) {
		i.cursor--
	}

	// Skip to start of word
	for i.cursor > 0 && !unicode.IsSpace(i.value[i.cursor-1]) {
		i.cursor--
	}
}

func (i *Input) moveWordForward() {
	if i.cursor >= len(i.value) {
		return
	}

	// Skip current word
	for i.cursor < len(i.value) && !unicode.IsSpace(i.value[i.cursor]) {
		i.cursor++
	}

	// Skip spaces
	for i.cursor < len(i.value) && unicode.IsSpace(i.value[i.cursor]) {
		i.cursor++
	}
}

func (i *Input) deleteWordBackward() {
	if i.cursor == 0 {
		return
	}

	start := i.cursor

	// Skip any spaces
	for i.cursor > 0 && unicode.IsSpace(i.value[i.cursor-1]) {
		i.cursor--
	}

	// Skip to start of word
	for i.cursor > 0 && !unicode.IsSpace(i.value[i.cursor-1]) {
		i.cursor--
	}

	i.value = append(i.value[:i.cursor], i.value[start:]...)
}

func (i *Input) historyPrev() {
	if len(i.history) == 0 {
		return
	}

	if i.historyIndex < len(i.history)-1 {
		i.historyIndex++
		i.SetValue(i.history[len(i.history)-1-i.historyIndex])
	}
}

func (i *Input) historyNext() {
	if i.historyIndex > 0 {
		i.historyIndex--
		i.SetValue(i.history[len(i.history)-1-i.historyIndex])
	} else if i.historyIndex == 0 {
		i.historyIndex = -1
		i.Reset()
	}
}

// View renders the input
func (i *Input) View() string {
	if len(i.value) == 0 && !i.focused {
		return PlaceholderStyle.Render(i.placeholder)
	}

	var sb strings.Builder

	// Render value with cursor
	for idx, r := range i.value {
		if idx == i.cursor && i.focused {
			sb.WriteString(lipgloss.NewStyle().Reverse(true).Render(string(r)))
		} else {
			sb.WriteRune(r)
		}
	}

	// Cursor at end
	if i.cursor == len(i.value) && i.focused {
		sb.WriteString(lipgloss.NewStyle().Reverse(true).Render(" "))
	}

	result := sb.String()
	if result == "" {
		result = PlaceholderStyle.Render(i.placeholder)
	}

	return result
}

// CursorPosition returns the cursor position
func (i *Input) CursorPosition() int {
	return i.cursor
}
