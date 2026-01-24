package terminal

import (
	"bufio"
	"io"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

var escapeSeqRegex = regexp.MustCompile(`\x1b\[([0-9;]*)([a-zA-Z])`)

// Emulator is a VT100-compatible terminal emulator
type Emulator struct {
	Screen       *Screen
	pty          *PTY
	mu           sync.RWMutex
	outputChan   chan string
	done         chan struct{}
	scrollback   []string
	maxScrollback int
}

// NewEmulator creates a new terminal emulator
func NewEmulator(width, height int) (*Emulator, error) {
	p, err := NewPTY()
	if err != nil {
		return nil, err
	}

	e := &Emulator{
		Screen:       NewScreen(width, height),
		pty:          p,
		outputChan:   make(chan string, 100),
		done:         make(chan struct{}),
		scrollback:   make([]string, 0),
		maxScrollback: 10000,
	}

	// Resize the PTY to match
	p.Resize(uint16(height), uint16(width))

	// Start reading from PTY
	go e.readLoop()

	return e, nil
}

// readLoop continuously reads from the PTY and processes output
func (e *Emulator) readLoop() {
	reader := bufio.NewReader(e.pty)
	buf := make([]byte, 4096)

	for {
		select {
		case <-e.done:
			return
		default:
			n, err := reader.Read(buf)
			if err != nil {
				if err != io.EOF {
					// Log error if needed
				}
				return
			}

			if n > 0 {
				e.processOutput(string(buf[:n]))
			}
		}
	}
}

// processOutput processes terminal output and updates the screen
func (e *Emulator) processOutput(data string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	i := 0
	for i < len(data) {
		if data[i] == '\x1b' && i+1 < len(data) && data[i+1] == '[' {
			// Find the end of the escape sequence
			end := i + 2
			for end < len(data) && !isEscapeTerminator(data[end]) {
				end++
			}
			if end < len(data) {
				e.processEscapeSequence(data[i+2 : end+1])
				i = end + 1
				continue
			}
		}

		// Regular character
		r, size := utf8.DecodeRuneInString(data[i:])
		if r != utf8.RuneError {
			e.Screen.WriteRune(r)
		}
		i += size
	}

	// Notify listeners of update
	select {
	case e.outputChan <- data:
	default:
		// Channel full, skip
	}
}

func isEscapeTerminator(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

// processEscapeSequence handles ANSI escape sequences
func (e *Emulator) processEscapeSequence(seq string) {
	if len(seq) == 0 {
		return
	}

	cmd := seq[len(seq)-1]
	params := seq[:len(seq)-1]

	switch cmd {
	case 'm': // SGR (Select Graphic Rendition)
		e.Screen.currentStyle = ParseAnsiColor(params)

	case 'H', 'f': // Cursor position
		row, col := 1, 1
		if params != "" {
			parts := strings.Split(params, ";")
			if len(parts) >= 1 && parts[0] != "" {
				row, _ = strconv.Atoi(parts[0])
			}
			if len(parts) >= 2 && parts[1] != "" {
				col, _ = strconv.Atoi(parts[1])
			}
		}
		e.Screen.CursorY = row - 1
		e.Screen.CursorX = col - 1

	case 'A': // Cursor up
		n := 1
		if params != "" {
			n, _ = strconv.Atoi(params)
		}
		e.Screen.CursorY -= n
		if e.Screen.CursorY < 0 {
			e.Screen.CursorY = 0
		}

	case 'B': // Cursor down
		n := 1
		if params != "" {
			n, _ = strconv.Atoi(params)
		}
		e.Screen.CursorY += n
		if e.Screen.CursorY >= e.Screen.Height {
			e.Screen.CursorY = e.Screen.Height - 1
		}

	case 'C': // Cursor forward
		n := 1
		if params != "" {
			n, _ = strconv.Atoi(params)
		}
		e.Screen.CursorX += n
		if e.Screen.CursorX >= e.Screen.Width {
			e.Screen.CursorX = e.Screen.Width - 1
		}

	case 'D': // Cursor back
		n := 1
		if params != "" {
			n, _ = strconv.Atoi(params)
		}
		e.Screen.CursorX -= n
		if e.Screen.CursorX < 0 {
			e.Screen.CursorX = 0
		}

	case 'J': // Erase in display
		n := 0
		if params != "" {
			n, _ = strconv.Atoi(params)
		}
		switch n {
		case 0: // Clear from cursor to end of screen
			for x := e.Screen.CursorX; x < e.Screen.Width; x++ {
				e.Screen.Cells[e.Screen.CursorY][x] = Cell{Char: ' ', Style: lipgloss.NewStyle()}
			}
			for y := e.Screen.CursorY + 1; y < e.Screen.Height; y++ {
				for x := 0; x < e.Screen.Width; x++ {
					e.Screen.Cells[y][x] = Cell{Char: ' ', Style: lipgloss.NewStyle()}
				}
			}
		case 1: // Clear from start to cursor
			for y := 0; y < e.Screen.CursorY; y++ {
				for x := 0; x < e.Screen.Width; x++ {
					e.Screen.Cells[y][x] = Cell{Char: ' ', Style: lipgloss.NewStyle()}
				}
			}
			for x := 0; x <= e.Screen.CursorX; x++ {
				e.Screen.Cells[e.Screen.CursorY][x] = Cell{Char: ' ', Style: lipgloss.NewStyle()}
			}
		case 2: // Clear entire screen
			e.Screen.Clear()
		}

	case 'K': // Erase in line
		n := 0
		if params != "" {
			n, _ = strconv.Atoi(params)
		}
		switch n {
		case 0: // Clear from cursor to end of line
			for x := e.Screen.CursorX; x < e.Screen.Width; x++ {
				e.Screen.Cells[e.Screen.CursorY][x] = Cell{Char: ' ', Style: lipgloss.NewStyle()}
			}
		case 1: // Clear from start of line to cursor
			for x := 0; x <= e.Screen.CursorX; x++ {
				e.Screen.Cells[e.Screen.CursorY][x] = Cell{Char: ' ', Style: lipgloss.NewStyle()}
			}
		case 2: // Clear entire line
			for x := 0; x < e.Screen.Width; x++ {
				e.Screen.Cells[e.Screen.CursorY][x] = Cell{Char: ' ', Style: lipgloss.NewStyle()}
			}
		}

	case 'r': // Set scrolling region
		top, bottom := 1, e.Screen.Height
		if params != "" {
			parts := strings.Split(params, ";")
			if len(parts) >= 1 && parts[0] != "" {
				top, _ = strconv.Atoi(parts[0])
			}
			if len(parts) >= 2 && parts[1] != "" {
				bottom, _ = strconv.Atoi(parts[1])
			}
		}
		e.Screen.ScrollTop = top - 1
		e.Screen.ScrollBottom = bottom - 1
	}
}

// Write sends input to the PTY
func (e *Emulator) Write(data string) error {
	_, err := e.pty.WriteString(data)
	return err
}

// WriteRaw sends raw bytes to the PTY
func (e *Emulator) WriteRaw(data []byte) error {
	_, err := e.pty.Write(data)
	return err
}

// Resize resizes the terminal
func (e *Emulator) Resize(width, height int) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.Screen.Resize(width, height)
	return e.pty.Resize(uint16(height), uint16(width))
}

// Render returns the current screen content
func (e *Emulator) Render() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.Screen.Render()
}

// OutputChan returns a channel that receives terminal output
func (e *Emulator) OutputChan() <-chan string {
	return e.outputChan
}

// Close closes the emulator
func (e *Emulator) Close() error {
	close(e.done)
	return e.pty.Close()
}

// GetCursorPosition returns the current cursor position
func (e *Emulator) GetCursorPosition() (x, y int) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.Screen.CursorX, e.Screen.CursorY
}

// Tick returns a command to poll for terminal updates
func (e *Emulator) Tick() <-chan time.Time {
	return time.After(16 * time.Millisecond) // ~60fps
}
