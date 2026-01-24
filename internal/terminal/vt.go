package terminal

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ANSI escape sequence patterns
var (
	ansiRegex     = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)
	ansiColorCode = regexp.MustCompile(`\x1b\[([0-9;]*)m`)
)

// Cell represents a single character cell in the terminal
type Cell struct {
	Char  rune
	Style lipgloss.Style
}

// Screen represents the terminal screen buffer
type Screen struct {
	Cells       [][]Cell
	CursorX     int
	CursorY     int
	Width       int
	Height      int
	ScrollTop   int
	ScrollBottom int
	currentStyle lipgloss.Style
}

// NewScreen creates a new screen buffer
func NewScreen(width, height int) *Screen {
	s := &Screen{
		Width:        width,
		Height:       height,
		ScrollTop:    0,
		ScrollBottom: height - 1,
		currentStyle: lipgloss.NewStyle(),
	}
	s.Cells = make([][]Cell, height)
	for i := range s.Cells {
		s.Cells[i] = make([]Cell, width)
		for j := range s.Cells[i] {
			s.Cells[i][j] = Cell{Char: ' ', Style: lipgloss.NewStyle()}
		}
	}
	return s
}

// Resize resizes the screen buffer
func (s *Screen) Resize(width, height int) {
	newCells := make([][]Cell, height)
	for i := range newCells {
		newCells[i] = make([]Cell, width)
		for j := range newCells[i] {
			if i < len(s.Cells) && j < len(s.Cells[i]) {
				newCells[i][j] = s.Cells[i][j]
			} else {
				newCells[i][j] = Cell{Char: ' ', Style: lipgloss.NewStyle()}
			}
		}
	}
	s.Cells = newCells
	s.Width = width
	s.Height = height
	s.ScrollBottom = height - 1

	// Adjust cursor position
	if s.CursorX >= width {
		s.CursorX = width - 1
	}
	if s.CursorY >= height {
		s.CursorY = height - 1
	}
}

// Clear clears the screen
func (s *Screen) Clear() {
	for i := range s.Cells {
		for j := range s.Cells[i] {
			s.Cells[i][j] = Cell{Char: ' ', Style: lipgloss.NewStyle()}
		}
	}
	s.CursorX = 0
	s.CursorY = 0
}

// ScrollUp scrolls the screen up by one line
func (s *Screen) ScrollUp() {
	// Move all lines up
	for i := s.ScrollTop; i < s.ScrollBottom; i++ {
		s.Cells[i] = s.Cells[i+1]
	}
	// Clear the bottom line
	s.Cells[s.ScrollBottom] = make([]Cell, s.Width)
	for j := range s.Cells[s.ScrollBottom] {
		s.Cells[s.ScrollBottom][j] = Cell{Char: ' ', Style: lipgloss.NewStyle()}
	}
}

// WriteRune writes a rune at the current cursor position
func (s *Screen) WriteRune(r rune) {
	if s.CursorX >= s.Width {
		s.CursorX = 0
		s.CursorY++
		if s.CursorY > s.ScrollBottom {
			s.ScrollUp()
			s.CursorY = s.ScrollBottom
		}
	}

	if s.CursorY < 0 || s.CursorY >= s.Height {
		return
	}

	switch r {
	case '\n':
		s.CursorY++
		if s.CursorY > s.ScrollBottom {
			s.ScrollUp()
			s.CursorY = s.ScrollBottom
		}
	case '\r':
		s.CursorX = 0
	case '\t':
		// Move to next tab stop (every 8 columns)
		s.CursorX = ((s.CursorX / 8) + 1) * 8
		if s.CursorX >= s.Width {
			s.CursorX = s.Width - 1
		}
	case '\b':
		if s.CursorX > 0 {
			s.CursorX--
		}
	case '\x07': // Bell
		// Ignore bell
	default:
		if s.CursorX < s.Width && s.CursorY < s.Height {
			s.Cells[s.CursorY][s.CursorX] = Cell{Char: r, Style: s.currentStyle}
			s.CursorX++
		}
	}
}

// Render returns the screen as a string
func (s *Screen) Render() string {
	var sb strings.Builder
	for i, row := range s.Cells {
		for _, cell := range row {
			if cell.Char == 0 {
				sb.WriteRune(' ')
			} else {
				sb.WriteString(cell.Style.Render(string(cell.Char)))
			}
		}
		if i < len(s.Cells)-1 {
			sb.WriteRune('\n')
		}
	}
	return sb.String()
}

// StripAnsi removes ANSI escape sequences from a string
func StripAnsi(s string) string {
	return ansiRegex.ReplaceAllString(s, "")
}

// ParseAnsiColor parses ANSI color codes and returns a lipgloss style
func ParseAnsiColor(codes string) lipgloss.Style {
	style := lipgloss.NewStyle()
	parts := strings.Split(codes, ";")

	for i := 0; i < len(parts); i++ {
		switch parts[i] {
		case "0", "":
			style = lipgloss.NewStyle()
		case "1":
			style = style.Bold(true)
		case "2":
			style = style.Faint(true)
		case "3":
			style = style.Italic(true)
		case "4":
			style = style.Underline(true)
		case "7":
			style = style.Reverse(true)
		case "30":
			style = style.Foreground(lipgloss.Color("0"))
		case "31":
			style = style.Foreground(lipgloss.Color("1"))
		case "32":
			style = style.Foreground(lipgloss.Color("2"))
		case "33":
			style = style.Foreground(lipgloss.Color("3"))
		case "34":
			style = style.Foreground(lipgloss.Color("4"))
		case "35":
			style = style.Foreground(lipgloss.Color("5"))
		case "36":
			style = style.Foreground(lipgloss.Color("6"))
		case "37":
			style = style.Foreground(lipgloss.Color("7"))
		case "40":
			style = style.Background(lipgloss.Color("0"))
		case "41":
			style = style.Background(lipgloss.Color("1"))
		case "42":
			style = style.Background(lipgloss.Color("2"))
		case "43":
			style = style.Background(lipgloss.Color("3"))
		case "44":
			style = style.Background(lipgloss.Color("4"))
		case "45":
			style = style.Background(lipgloss.Color("5"))
		case "46":
			style = style.Background(lipgloss.Color("6"))
		case "47":
			style = style.Background(lipgloss.Color("7"))
		case "90":
			style = style.Foreground(lipgloss.Color("8"))
		case "91":
			style = style.Foreground(lipgloss.Color("9"))
		case "92":
			style = style.Foreground(lipgloss.Color("10"))
		case "93":
			style = style.Foreground(lipgloss.Color("11"))
		case "94":
			style = style.Foreground(lipgloss.Color("12"))
		case "95":
			style = style.Foreground(lipgloss.Color("13"))
		case "96":
			style = style.Foreground(lipgloss.Color("14"))
		case "97":
			style = style.Foreground(lipgloss.Color("15"))
		case "38":
			// 256 color or RGB foreground
			if i+2 < len(parts) && parts[i+1] == "5" {
				style = style.Foreground(lipgloss.Color(parts[i+2]))
				i += 2
			}
		case "48":
			// 256 color or RGB background
			if i+2 < len(parts) && parts[i+1] == "5" {
				style = style.Background(lipgloss.Color(parts[i+2]))
				i += 2
			}
		}
	}

	return style
}
