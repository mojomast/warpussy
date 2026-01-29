package history

import (
	"fmt"
	"testing"
)

func TestHistory_Search(t *testing.T) {
	h := NewHistory(100)
	h.Add("Git commit")
	h.Add("Docker run")
	h.Add("go test")
	h.Add("Grep pattern")
	h.Add("Café")

	tests := []struct {
		query    string
		expected int
	}{
		{"git", 1},
		{"DOCKER", 1},
		{"st", 1}, // matches test
		{"missing", 0},
		{"re", 1}, // Grep
		{"fé", 1}, // Café
		{"café", 1}, // Café
		{"CAFÉ", 1}, // Café
	}

	for _, tt := range tests {
		results := h.Search(tt.query)
		if len(results) != tt.expected {
			t.Errorf("Search(%q) returned %d results, expected %d", tt.query, len(results), tt.expected)
			for _, r := range results {
				t.Logf("Found: %s", r.Command)
			}
		}
	}
}

func BenchmarkHistory_Search(b *testing.B) {
	h := NewHistory(100000) // Large enough to hold all
	// Fill with some data
	for i := 0; i < 1000; i++ {
		h.Add(fmt.Sprintf("Command %d with some extra text to make it longer", i))
		h.Add(fmt.Sprintf("Another command %d", i))
		h.Add("git status")
		h.Add("docker ps")
		h.Add("kubectl get pods")
	}

	// Total entries = 5000

	query := "command 50"

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		h.Search(query)
	}
}
