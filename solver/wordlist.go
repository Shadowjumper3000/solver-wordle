package solver

import (
	"bufio"
	"embed"
	"strings"
)

//go:embed wordlist_allowed.txt
var allowedFS embed.FS

// LoadAllowed reads and returns the embedded allowed guess word list.
// Words are filtered to exactly 5 lowercase letters.
func LoadAllowed() ([]string, error) {
	return loadWordList(allowedFS, "wordlist_allowed.txt")
}

// loadWordList parses a one-word-per-line embedded file, returning only valid
// 5-letter lowercase words.
func loadWordList(fs embed.FS, name string) ([]string, error) {
	f, err := fs.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var words []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		w := strings.TrimSpace(scanner.Text())
		w = strings.ToLower(w)
		if len(w) != 5 {
			continue
		}
		if !isAlpha(w) {
			continue
		}
		words = append(words, w)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return words, nil
}

// isAlpha checks that all characters in s are lowercase a-z.
func isAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}
