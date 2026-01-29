package history

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSave(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir, err := os.MkdirTemp("", "history_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	historyFile := filepath.Join(tmpDir, "history")
	h := NewHistory(100)
	h.SetFilePath(historyFile)

	// Add some entries
	commands := []string{"ls", "cd /tmp", "echo hello"}
	for _, cmd := range commands {
		h.Add(cmd)
	}

	// Save to file
	if err := h.Save(); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Read file content
	content, err := os.ReadFile(historyFile)
	if err != nil {
		t.Fatalf("Failed to read history file: %v", err)
	}

	expected := strings.Join(commands, "\n") + "\n"
	if string(content) != expected {
		t.Errorf("File content mismatch.\nExpected:\n%q\nGot:\n%q", expected, string(content))
	}
}

func BenchmarkSave(b *testing.B) {
	// Create a temporary directory for testing
	tmpDir, err := os.MkdirTemp("", "history_bench")
	if err != nil {
		b.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	historyFile := filepath.Join(tmpDir, "history")
	h := NewHistory(10000) // Large enough to hold all entries
	h.SetFilePath(historyFile)

	// Populate with 5000 entries
	for i := 0; i < 5000; i++ {
		h.Add(fmt.Sprintf("command number %d with some extra arguments to make it longer", i))
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := h.Save(); err != nil {
			b.Fatalf("Save failed: %v", err)
		}
	}
}
