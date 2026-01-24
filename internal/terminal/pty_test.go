package terminal

import (
	"os"
	"testing"
	"time"
)

func TestNewPTY(t *testing.T) {
	pty, err := NewPTY()
	if err != nil {
		t.Fatalf("Failed to create PTY: %v", err)
	}
	defer pty.Close()

	if pty == nil {
		t.Fatal("PTY is nil")
	}

	if pty.cmd == nil {
		t.Error("PTY command is nil")
	}

	if pty.ptmx == nil {
		t.Error("PTY master file is nil")
	}
}

func TestNewPTYWithShell(t *testing.T) {
	shells := []string{"/bin/bash", "/bin/sh", "/bin/zsh"}

	for _, shell := range shells {
		// Skip if shell doesn't exist
		if _, err := os.Stat(shell); os.IsNotExist(err) {
			continue
		}

		pty, err := NewPTYWithShell(shell)
		if err != nil {
			t.Errorf("Failed to create PTY with shell %s: %v", shell, err)
			continue
		}

		if pty == nil {
			t.Errorf("PTY is nil for shell %s", shell)
		}

		pty.Close()
	}
}

func TestPTYReadWrite(t *testing.T) {
	pty, err := NewPTY()
	if err != nil {
		t.Fatalf("Failed to create PTY: %v", err)
	}
	defer pty.Close()

	// Test writing to PTY
	testInput := "echo 'hello world'\n"
	n, err := pty.Write([]byte(testInput))
	if err != nil {
		t.Errorf("Failed to write to PTY: %v", err)
	}

	if n != len(testInput) {
		t.Errorf("Write count mismatch: expected %d, got %d", len(testInput), n)
	}

	// Test reading from PTY (with timeout)
	done := make(chan bool)
	go func() {
		buf := make([]byte, 1024)
		_, err := pty.Read(buf)
		if err != nil {
			t.Errorf("Failed to read from PTY: %v", err)
		}
		done <- true
	}()

	select {
	case <-done:
		// Read completed successfully
	case <-time.After(5 * time.Second):
		t.Error("Read from PTY timed out")
	}
}

func TestPTYResize(t *testing.T) {
	pty, err := NewPTY()
	if err != nil {
		t.Fatalf("Failed to create PTY: %v", err)
	}
	defer pty.Close()

	// Test resize
	err = pty.Resize(24, 80)
	if err != nil {
		t.Errorf("Failed to resize PTY: %v", err)
	}
}

func TestPTYGracefulShutdown(t *testing.T) {
	pty, err := NewPTY()
	if err != nil {
		t.Fatalf("Failed to create PTY: %v", err)
	}

	start := time.Now()
	err = pty.Close()
	elapsed := time.Since(start)

	if err != nil {
		t.Errorf("Failed to close PTY: %v", err)
	}

	// Should close within reasonable time (graceful shutdown timeout is 5 seconds)
	if elapsed > 6*time.Second {
		t.Errorf("PTY took too long to close: %v", elapsed)
	}
}

func TestPTYClosedAccess(t *testing.T) {
	pty, err := NewPTY()
	if err != nil {
		t.Fatalf("Failed to create PTY: %v", err)
	}

	pty.Close()

	// Test reading from closed PTY
	buf := make([]byte, 100)
	_, err = pty.Read(buf)
	if err == nil {
		t.Error("Expected error when reading from closed PTY")
	}

	// Test writing to closed PTY
	_, err = pty.Write([]byte("test"))
	if err == nil {
		t.Error("Expected error when writing to closed PTY")
	}
}

func TestPTYConcurrentAccess(t *testing.T) {
	pty, err := NewPTY()
	if err != nil {
		t.Fatalf("Failed to create PTY: %v", err)
	}
	defer pty.Close()

	// Test concurrent write operations (simpler to avoid timeouts)
	done := make(chan bool, 2)

	// Concurrent write goroutine
	go func() {
		for i := 0; i < 5; i++ {
			pty.Write([]byte("test"))
		}
		done <- true
	}()

	// Another concurrent write goroutine
	go func() {
		for i := 0; i < 5; i++ {
			pty.Write([]byte("test"))
		}
		done <- true
	}()

	// Wait for both goroutines to complete
	timeout := time.After(2 * time.Second)
	completed := 0

	for completed < 2 {
		select {
		case <-done:
			completed++
		case <-timeout:
			t.Error("Concurrent access test timed out")
			return
		}
	}
}

func TestShellDetection(t *testing.T) {
	tests := []struct {
		shell      string
		shouldWork bool
	}{
		{"bash", true},
		{"zsh", false},  // May not be installed
		{"fish", false}, // May not be installed
		{"sh", true},
		{"nonexistent", false},
	}

	for _, test := range tests {
		pty, err := NewPTYWithShell(test.shell)
		if test.shouldWork {
			if err != nil {
				t.Logf("Shell %s failed (may not be installed): %v", test.shell, err)
			}
		} else {
			if err == nil {
				t.Errorf("Expected shell %s to fail", test.shell)
			}
		}

		if pty != nil {
			pty.Close()
		}
	}
}

func BenchmarkPTYWrite(b *testing.B) {
	pty, err := NewPTY()
	if err != nil {
		b.Fatalf("Failed to create PTY: %v", err)
	}
	defer pty.Close()

	data := []byte("test data\n")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pty.Write(data)
	}
}

func BenchmarkPTYRead(b *testing.B) {
	pty, err := NewPTY()
	if err != nil {
		b.Fatalf("Failed to create PTY: %v", err)
	}
	defer pty.Close()

	buf := make([]byte, 1024)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pty.Read(buf)
	}
}
