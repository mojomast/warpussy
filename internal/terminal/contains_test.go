package terminal

import (
	"strings"
	"testing"
)

func TestContains(t *testing.T) {
	tests := []struct {
		s      string
		substr string
		want   bool
	}{
		{"", "", true},
		{"hello", "", true},
		{"", "a", false},
		{"hello", "ell", true},
		{"hello", "hello", true},
		{"hello", "he", true},
		{"hello", "lo", true},
		{"hello", "x", false},
		{"hello", "help", false},
		{"bananana", "nana", true},
	}

	for _, tt := range tests {
		got := contains(tt.s, tt.substr)
		if got != tt.want {
			t.Errorf("contains(%q, %q) = %v; want %v", tt.s, tt.substr, got, tt.want)
		}
	}
}

func TestContainsMatchesStdLib(t *testing.T) {
	tests := []struct {
		s      string
		substr string
	}{
		{"", ""},
		{"hello", ""},
		{"", "a"},
		{"hello", "ell"},
		{"hello", "hello"},
		{"hello", "he"},
		{"hello", "lo"},
		{"hello", "x"},
		{"hello", "help"},
		{"bananana", "nana"},
		{"a long string to search in", "search"},
		{"unicode content ⌘", "⌘"},
	}

	for _, tt := range tests {
		got := contains(tt.s, tt.substr)
		want := strings.Contains(tt.s, tt.substr)
		if got != want {
			t.Errorf("contains(%q, %q) behavior differs from strings.Contains: got %v, want %v", tt.s, tt.substr, got, want)
		}
	}
}

func TestStartsWith(t *testing.T) {
	tests := []struct {
		s      string
		prefix string
		want   bool
	}{
		{"", "", true},
		{"hello", "", true},
		{"", "a", false},
		{"hello", "he", true},
		{"hello", "hello", true},
		{"hello", "lo", false},
	}
	for _, tt := range tests {
		got := startsWith(tt.s, tt.prefix)
		if got != tt.want {
			t.Errorf("startsWith(%q, %q) = %v; want %v", tt.s, tt.prefix, got, tt.want)
		}
	}
}

func BenchmarkContains(b *testing.B) {
	s := "some reasonably long string that we might want to search inside of to check if it contains a substring"
	substr := "search"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		contains(s, substr)
	}
}

func BenchmarkContains_NotFound(b *testing.B) {
	s := "some reasonably long string that we might want to search inside of to check if it contains a substring"
	substr := "missing"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		contains(s, substr)
	}
}

func BenchmarkStartsWith(b *testing.B) {
	s := "TERM=xterm-256color"
	prefix := "TERM="

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		startsWith(s, prefix)
	}
}
