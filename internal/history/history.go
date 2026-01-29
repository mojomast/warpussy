package history

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Entry represents a history entry
type Entry struct {
	Command   string
	Directory string
	Timestamp time.Time
	ExitCode  int
}

// History manages command history
type History struct {
	entries  []Entry
	filePath string
	maxSize  int
	mu       sync.RWMutex
}

// NewHistory creates a new history manager
func NewHistory(maxSize int) *History {
	h := &History{
		entries: make([]Entry, 0),
		maxSize: maxSize,
	}

	// Set default history file path
	homeDir, err := os.UserHomeDir()
	if err == nil {
		h.filePath = filepath.Join(homeDir, ".warp_history")
	}

	return h
}

// SetFilePath sets the history file path
func (h *History) SetFilePath(path string) {
	h.filePath = path
}

// Load loads history from file
func (h *History) Load() error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.filePath == "" {
		return nil
	}

	file, err := os.Open(h.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			h.entries = append(h.entries, Entry{
				Command:   line,
				Timestamp: time.Now(),
			})
		}
	}

	// Keep only the last maxSize entries
	if len(h.entries) > h.maxSize {
		h.entries = h.entries[len(h.entries)-h.maxSize:]
	}

	return scanner.Err()
}

// Save saves history to file
func (h *History) Save() error {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if h.filePath == "" {
		return nil
	}

	file, err := os.Create(h.filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := bufio.NewWriter(file)
	for _, entry := range h.entries {
		writer.WriteString(entry.Command + "\n")
	}

	return writer.Flush()
}

// Add adds a command to history
func (h *History) Add(command string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	command = strings.TrimSpace(command)
	if command == "" {
		return
	}

	// Don't add duplicates of the last command
	if len(h.entries) > 0 && h.entries[len(h.entries)-1].Command == command {
		return
	}

	h.entries = append(h.entries, Entry{
		Command:   command,
		Timestamp: time.Now(),
	})

	// Trim to max size
	if len(h.entries) > h.maxSize {
		h.entries = h.entries[len(h.entries)-h.maxSize:]
	}
}

// AddWithDetails adds a command with additional details
func (h *History) AddWithDetails(command, directory string, exitCode int) {
	h.mu.Lock()
	defer h.mu.Unlock()

	command = strings.TrimSpace(command)
	if command == "" {
		return
	}

	h.entries = append(h.entries, Entry{
		Command:   command,
		Directory: directory,
		Timestamp: time.Now(),
		ExitCode:  exitCode,
	})

	if len(h.entries) > h.maxSize {
		h.entries = h.entries[len(h.entries)-h.maxSize:]
	}
}

// GetCommands returns all commands as a string slice
func (h *History) GetCommands() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	commands := make([]string, len(h.entries))
	for i, entry := range h.entries {
		commands[i] = entry.Command
	}
	return commands
}

// GetEntries returns all entries
func (h *History) GetEntries() []Entry {
	h.mu.RLock()
	defer h.mu.RUnlock()

	entries := make([]Entry, len(h.entries))
	copy(entries, h.entries)
	return entries
}

// Search searches history for commands matching the query
func (h *History) Search(query string) []Entry {
	h.mu.RLock()
	defer h.mu.RUnlock()

	query = strings.ToLower(query)
	var results []Entry

	for _, entry := range h.entries {
		if containsFold(entry.Command, query) {
			results = append(results, entry)
		}
	}

	return results
}

// containsFold checks if substr is in s, ignoring case.
// substr must be already lowercased.
func containsFold(s, substr string) bool {
	if substr == "" {
		return true
	}

	pr, pSize := utf8.DecodeRuneInString(substr)
	restSubstr := substr[pSize:]

	for i, r := range s {
		rLower := r
		if r < utf8.RuneSelf {
			if 'A' <= r && r <= 'Z' {
				rLower = rune(byte(r) + 'a' - 'A')
			}
		} else {
			rLower = unicode.ToLower(r)
		}

		if rLower == pr {
			lenR := 1
			if r >= utf8.RuneSelf {
				lenR = utf8.RuneLen(r)
			}

			if hasPrefixFold(s[i+lenR:], restSubstr) {
				return true
			}
		}
	}
	return false
}

// hasPrefixFold checks if s starts with prefix (case insensitive).
// prefix is assumed to be lowercased.
func hasPrefixFold(s, prefix string) bool {
	si := 0
	for _, pr := range prefix {
		if si >= len(s) {
			return false
		}

		sr, size := utf8.DecodeRuneInString(s[si:])
		if sr == utf8.RuneError {
			// consume 1 byte if invalid utf8
			// strings.ToLower replaces invalid utf8 with \uFFFD.
			// pr (from lowercased prefix) might be \uFFFD.
			// unicode.ToLower(\uFFFD) is \uFFFD.
			// So this should work.
		}

		// Lowercase sr
		if sr < utf8.RuneSelf {
			if 'A' <= sr && sr <= 'Z' {
				sr += 'a' - 'A'
			}
		} else {
			sr = unicode.ToLower(sr)
		}

		if sr != pr {
			return false
		}

		si += size
	}
	return true
}

// SearchPrefix searches for commands starting with the prefix
func (h *History) SearchPrefix(prefix string) []Entry {
	h.mu.RLock()
	defer h.mu.RUnlock()

	var results []Entry

	for _, entry := range h.entries {
		if strings.HasPrefix(entry.Command, prefix) {
			results = append(results, entry)
		}
	}

	return results
}

// GetRecent returns the N most recent commands
func (h *History) GetRecent(n int) []Entry {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if n > len(h.entries) {
		n = len(h.entries)
	}

	recent := make([]Entry, n)
	copy(recent, h.entries[len(h.entries)-n:])
	return recent
}

// Clear clears all history
func (h *History) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.entries = make([]Entry, 0)
}

// Len returns the number of history entries
func (h *History) Len() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.entries)
}

// Get returns the entry at the given index (0 = oldest)
func (h *History) Get(index int) (Entry, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if index < 0 || index >= len(h.entries) {
		return Entry{}, false
	}
	return h.entries[index], true
}

// GetReverse returns the entry at the given reverse index (0 = newest)
func (h *History) GetReverse(index int) (Entry, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	actualIndex := len(h.entries) - 1 - index
	if actualIndex < 0 || actualIndex >= len(h.entries) {
		return Entry{}, false
	}
	return h.entries[actualIndex], true
}
