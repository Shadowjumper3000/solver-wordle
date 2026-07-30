// Package pattern defines Wordle constraint types and the Matches algorithm.
// It is the core engine for determining whether a candidate word satisfies
// a set of green/yellow/gray letter-position constraints.
package pattern

// Status represents the Wordle feedback status for a single letter-position pair.
type Status int

const (
	Absent  Status = iota // gray: letter NOT in solution
	Present               // yellow: letter IS in solution, NOT at this position
	Correct               // green: letter IS in solution, exactly at this position
)

// Constraint is a single letter-position feedback atom.
// Position is 0-indexed (0-4 for a 5-letter word).
// Letter is lowercase a-z.
type Constraint struct {
	Position int    // 0-indexed position in the 5-letter word
	Letter   byte   // lowercase a-z
	Status   Status
}

// String returns a compact representation of the constraint for debugging.
func (c Constraint) String() string {
	var s string
	switch c.Status {
	case Absent:
		s = "gray"
	case Present:
		s = "yellow"
	case Correct:
		s = "green"
	}
	return string(c.Letter) + "@" + string(rune('0'+c.Position)) + ":" + s
}

const wordLen = 5

// Matches checks if a candidate word satisfies all constraints using a
// three-pass algorithm that correctly handles duplicate letters.
//
// Algorithm:
//
//	Pass 1 (Greens): Verify correct-position letters and consume their count.
//	Pass 2 (Yellows): Verify present-but-wrong-position letters, ensuring
//	  position mismatch and sufficient remaining count.
//	Pass 3 (Grays): Verify all absent letters are truly exhausted (count == 0).
//
// Returns false for invalid input (wrong word length, out-of-bounds positions)
// — never panics.
func Matches(word string, constraints []Constraint) bool {
	// Guard: word must be exactly 5 letters.
	if len(word) != wordLen {
		return false
	}

	// Guard: validate all constraint positions.
	for _, c := range constraints {
		if c.Position < 0 || c.Position > 4 {
			return false
		}
	}

	// Build letter count of the word.
	var count [26]int
	for i := 0; i < wordLen; i++ {
		count[word[i]-'a']++
	}

	// Pass 1: Greens (Correct).
	for _, c := range constraints {
		if c.Status != Correct {
			continue
		}
		if word[c.Position] != c.Letter {
			return false
		}
		count[c.Letter-'a']--
	}

	// Pass 2: Yellows (Present).
	for _, c := range constraints {
		if c.Status != Present {
			continue
		}
		// Must not be at this position (would have been green).
		if word[c.Position] == c.Letter {
			return false
		}
		// Must have remaining occurrences available.
		if count[c.Letter-'a'] <= 0 {
			return false
		}
		count[c.Letter-'a']--
	}

	// Pass 3: Grays (Absent).
	for _, c := range constraints {
		if c.Status != Absent {
			continue
		}
		// If any unclaimed occurrences remain, the letter still appears
		// in the word beyond what greens/yellows have consumed.
		if count[c.Letter-'a'] > 0 {
			return false
		}
	}

	return true
}

// ComputePattern computes the [5]Status feedback pattern for a guess against
// a known solution. This mirrors Wordle's actual feedback algorithm and is
// used by the EntropyRanker to simulate outcomes efficiently.
//
// Algorithm (matching Wordle's rules):
//  1. Mark all exact matches as Correct and consume those positions.
//  2. For remaining guess letters, mark as Present if the letter exists at a
//     different, unconsumed position in the solution; otherwise mark Absent.
func ComputePattern(guess, solution string) [wordLen]Status {
	var result [wordLen]Status
	var used [wordLen]bool // tracks consumed solution positions

	// Pass 1: Greens.
	for i := 0; i < wordLen; i++ {
		if guess[i] == solution[i] {
			result[i] = Correct
			used[i] = true
		}
	}

	// Pass 2: Yellows & Grays.
	for i := 0; i < wordLen; i++ {
		if result[i] == Correct {
			continue
		}
		found := false
		for j := 0; j < wordLen; j++ {
			if used[j] {
				continue
			}
			if guess[i] == solution[j] {
				result[i] = Present
				used[j] = true
				found = true
				break
			}
		}
		if !found {
			result[i] = Absent
		}
	}

	return result
}

// PackPattern compacts a [5]Status feedback pattern into a uint32 for use
// as a hashmap key in the EntropyRanker. Each position uses 2 bits:
//
//	00 = Absent, 01 = Present, 10 = Correct
//
// The result is a 10-bit value (0–1023), fitting easily in uint32.
func PackPattern(p [wordLen]Status) uint32 {
	var packed uint32
	for i := 0; i < wordLen; i++ {
		packed <<= 2
		packed |= uint32(p[i]) // 0, 1, or 2 maps directly
	}
	return packed
}

// UnpackPattern reverses PackPattern, converting a packed uint32 back to a
// [5]Status pattern. Bits beyond the lower 10 are ignored.
func UnpackPattern(packed uint32) [wordLen]Status {
	var p [wordLen]Status
	for i := wordLen - 1; i >= 0; i-- {
		p[i] = Status(packed & 0x3)
		packed >>= 2
	}
	return p
}

// PatternString converts a [5]Status to a human-readable string using
// g=green, y=yellow, x=gray (e.g. "ggxyg").
func PatternString(p [wordLen]Status) string {
	b := make([]byte, wordLen)
	for i, s := range p {
		switch s {
		case Correct:
			b[i] = 'g'
		case Present:
			b[i] = 'y'
		default:
			b[i] = 'x'
		}
	}
	return string(b)
}

// ParsePattern parses a 5-character feedback string (g/y/x or g/y/-) into
// a [5]Status. Case-insensitive. Returns an error string if the pattern is
// invalid.
func ParsePattern(s string) ([wordLen]Status, error) {
	var p [wordLen]Status
	if len(s) != wordLen {
		return p, errInvalidPatternLength
	}
	for i := 0; i < wordLen; i++ {
		switch s[i] {
		case 'g', 'G':
			p[i] = Correct
		case 'y', 'Y':
			p[i] = Present
		case 'x', 'X', '-':
			p[i] = Absent
		default:
			return p, errInvalidPatternChar
		}
	}
	return p, nil
}

// Error sentinel values for pattern parsing.
var (
	errInvalidPatternLength = &PatternError{"pattern must be exactly 5 characters"}
	errInvalidPatternChar   = &PatternError{"pattern must contain only g, y, x, or -"}
)

// PatternError is the error type returned by ParsePattern.
type PatternError struct {
	msg string
}

func (e *PatternError) Error() string { return e.msg }
