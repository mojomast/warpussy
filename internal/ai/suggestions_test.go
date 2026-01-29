package ai

import (
	"testing"
)

func TestGetSuggestions(t *testing.T) {
	se := NewSuggestionEngine()

	tests := []struct {
		input    string
		expected string
	}{
		{"git", "git"},
		{"GIT", "git"},
		{"doc", "docker"},
	}

	for _, tt := range tests {
		suggestions := se.GetSuggestions(tt.input, 10)
		found := false
		for _, s := range suggestions {
			if s.Command == tt.expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("GetSuggestions(%q) did not return expected command %q", tt.input, tt.expected)
		}
	}
}

func BenchmarkGetSuggestions(b *testing.B) {
	se := NewSuggestionEngine()
	input := "git"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		se.GetSuggestions(input, 10)
	}
}
