package terminal

import (
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

// PTY represents a pseudo-terminal session
type PTY struct {
	cmd    *exec.Cmd
	ptmx   *os.File
	mu     sync.Mutex
	closed bool
}

// NewPTY creates a new PTY with the default shell
func NewPTY() (*PTY, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash"
	}
	return NewPTYWithShell(shell)
}

// NewPTYWithShell creates a new PTY with a specific shell
func NewPTYWithShell(shell string) (*PTY, error) {
	// Start the shell in interactive mode with login shell behavior
	var cmd *exec.Cmd
	switch {
	case contains(shell, "bash"):
		cmd = exec.Command(shell, "--login", "-i")
	case contains(shell, "zsh"):
		cmd = exec.Command(shell, "-l", "-i")
	case contains(shell, "fish"):
		cmd = exec.Command(shell, "-i", "-l")
	default:
		cmd = exec.Command(shell)
	}

	// Inherit and augment environment
	env := os.Environ()
	// Filter out conflicting TERM values and set our own
	filteredEnv := make([]string, 0, len(env)+3)
	for _, e := range env {
		if !startsWith(e, "TERM=") {
			filteredEnv = append(filteredEnv, e)
		}
	}
	// Set TERM to xterm-256color for broad compatibility
	filteredEnv = append(filteredEnv, "TERM=xterm-256color")
	// Ensure proper locale for UTF-8 support
	filteredEnv = append(filteredEnv, "LANG=en_US.UTF-8")
	filteredEnv = append(filteredEnv, "LC_ALL=en_US.UTF-8")
	cmd.Env = filteredEnv

	// Get initial window size from stdin if available
	var initialSize *pty.Winsize
	if ws, err := pty.GetsizeFull(os.Stdin); err == nil {
		initialSize = ws
	} else {
		// Default to reasonable size
		initialSize = &pty.Winsize{
			Rows: 24,
			Cols: 80,
			X:    0,
			Y:    0,
		}
	}

	// Start PTY with initial window size
	ptmx, err := pty.StartWithSize(cmd, initialSize)
	if err != nil {
		return nil, err
	}

	return &PTY{
		cmd:  cmd,
		ptmx: ptmx,
	}, nil
}

// contains checks if s contains substr
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && (s[len(s)-len(substr):] == substr || findSubstr(s, substr)))
}

func findSubstr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// startsWith checks if s starts with prefix
func startsWith(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

// Read reads from the PTY with thread-safe closed check
func (p *PTY) Read(b []byte) (int, error) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return 0, io.ErrClosedPipe
	}
	ptmx := p.ptmx // Copy reference while locked
	p.mu.Unlock()

	return ptmx.Read(b)
}

// Write writes to the PTY with thread-safe closed check
func (p *PTY) Write(b []byte) (int, error) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return 0, io.ErrClosedPipe
	}
	ptmx := p.ptmx // Copy reference while locked
	p.mu.Unlock()

	return ptmx.Write(b)
}

// WriteString writes a string to the PTY
func (p *PTY) WriteString(s string) (int, error) {
	return p.ptmx.WriteString(s)
}

// Resize resizes the PTY to the given dimensions
func (p *PTY) Resize(rows, cols uint16) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return io.ErrClosedPipe
	}

	// Try to get pixel dimensions from stdin for better compatibility
	var xpixel, ypixel uint16
	if ws, err := pty.GetsizeFull(os.Stdin); err == nil {
		xpixel = ws.X
		ypixel = ws.Y
	}

	return pty.Setsize(p.ptmx, &pty.Winsize{
		Rows: rows,
		Cols: cols,
		X:    xpixel,
		Y:    ypixel,
	})
}

// ResizeFull resizes the PTY with full window size information
func (p *PTY) ResizeFull(ws *pty.Winsize) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return io.ErrClosedPipe
	}

	return pty.Setsize(p.ptmx, ws)
}

// Close closes the PTY with graceful shutdown
// Sends SIGTERM first, waits up to 5 seconds, then forces SIGKILL if needed
func (p *PTY) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return nil
	}

	p.closed = true

	if p.cmd.Process == nil {
		return p.ptmx.Close()
	}

	// Step 1: Send graceful SIGTERM to allow cleanup
	p.cmd.Process.Signal(syscall.SIGTERM)

	// Step 2: Wait up to 5 seconds for graceful shutdown
	done := make(chan error, 1)
	go func() {
		done <- p.cmd.Wait()
	}()

	select {
	case <-done:
		// Shell exited gracefully - good!
	case <-time.After(5 * time.Second):
		// Timeout: shell didn't exit, force kill
		if p.cmd.Process != nil {
			p.cmd.Process.Kill()
		}
		// Wait for the kill to finish
		p.cmd.Wait()
	}

	return p.ptmx.Close()
}

// Wait waits for the shell process to exit
func (p *PTY) Wait() error {
	return p.cmd.Wait()
}

// Fd returns the file descriptor for the PTY master
func (p *PTY) Fd() uintptr {
	return p.ptmx.Fd()
}
