package config

import (
	"fmt"
	"testing"
)

func BenchmarkSearchHistory(b *testing.B) {
	cfg := DefaultConfig()
	// Populate history with a large number of items to make the impact visible
	cfg.QueryHistory = make([]string, 10000)
	for i := 0; i < 10000; i++ {
		cfg.QueryHistory[i] = fmt.Sprintf("History Item %d with some extra text to make it longer", i)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Search for a pattern that will appear in the middle
		cfg.SearchHistory("Item 500")
	}
}
