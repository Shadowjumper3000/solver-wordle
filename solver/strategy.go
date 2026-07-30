package solver

import (
	"math"
	"sort"

	"github.com/dahoe/solver-wordle/pattern"
)

// Strategy ranks candidate words by suitability as the next guess.
// Higher score = better next guess.
type Strategy interface {
	// Score returns a numeric score for a guess word given the current
	// candidate set. Higher is better.
	Score(guess string, candidates []string) float64

	// Name returns a human-readable strategy name.
	Name() string
}

// RankWords scores and sorts a list of guess words against the candidate set,
// returning them in descending score order.
func RankWords(strategy Strategy, guesses []string, candidates []string) []ScoredWord {
	scored := make([]ScoredWord, len(guesses))
	for i, g := range guesses {
		scored[i] = ScoredWord{
			Word:  g,
			Score: strategy.Score(g, candidates),
		}
	}
	sort.Slice(scored, func(i, j int) bool {
		return scored[i].Score > scored[j].Score
	})
	return scored
}

// --- FrequencyRanker ---

// FrequencyRanker scores words by letter position frequency.
// For each position 0–4, it counts how often each letter appears in the
// candidate set. The score is the sum of position-frequency for each letter
// in the guess word, normalized by candidate count.
//
// This is the default strategy — fast, intuitive, and performs well.
type FrequencyRanker struct{}

func (f *FrequencyRanker) Name() string { return "frequency" }

func (f *FrequencyRanker) Score(guess string, candidates []string) float64 {
	if len(candidates) == 0 {
		return 0
	}

	// Build position-frequency table: freq[pos][letter] = count.
	var freq [5][26]int
	for _, w := range candidates {
		for pos := 0; pos < 5; pos++ {
			freq[pos][w[pos]-'a']++
		}
	}

	n := float64(len(candidates))
	var score float64
	for pos := 0; pos < 5; pos++ {
		score += float64(freq[pos][guess[pos]-'a']) / n
	}
	return score
}

// --- EntropyRanker ---

// EntropyRanker scores words by expected information gain (entropy).
// For each guess, it simulates all possible feedback patterns across the
// candidate set and computes the expected reduction in candidate set size.
//
// This is more expensive but finds optimal guesses for hard-mode scenarios.
// When the candidate set exceeds 1,000 words, fall back to FrequencyRanker.
type EntropyRanker struct {
	// Fallback is used when candidates > fallbackThreshold (1,000).
	Fallback Strategy
	// GuessPool, if set, limits which words are considered as guesses.
	// If nil, candidates are used as the guess pool.
	GuessPool []string
}

const entropyFallbackThreshold = 1000

func (e *EntropyRanker) Name() string { return "entropy" }

func (e *EntropyRanker) Score(guess string, candidates []string) float64 {
	n := len(candidates)
	if n == 0 {
		return 0
	}

	// Fall back when too many candidates.
	if n > entropyFallbackThreshold {
		if e.Fallback != nil {
			return e.Fallback.Score(guess, candidates)
		}
		return (&FrequencyRanker{}).Score(guess, candidates)
	}

	// Precompute: for each candidate, what pattern does this guess produce?
	// Group candidates by their resulting pattern.
	patternCounts := make(map[uint32]int, n)
	for _, candidate := range candidates {
		p := pattern.ComputePattern(guess, candidate)
		packed := pattern.PackPattern(p)
		patternCounts[packed]++
	}

	// Entropy = -Σ (p_i * log2(p_i))
	// We use expected remaining candidates as the score proxy:
	//   E[size] = Σ (count / n) * count = Σ count² / n
	// Lower expected size = better. We negate so higher score = better.
	var expectedSize float64
	for _, count := range patternCounts {
		expectedSize += float64(count*count) / float64(n)
	}

	// We want lower expected size → return negative so higher = better.
	// But to keep scores positive and intuitive, return -expectedSize + n
	// (information gain = n - expected_size).
	return float64(n) - expectedSize
}

// SetGuessPool restricts the EntropyRanker to only consider the given words
// as potential guesses. This is useful for limiting to the answer list for
// performance.
func (e *EntropyRanker) SetGuessPool(pool []string) {
	e.GuessPool = pool
}

// --- Utility types ---

// ScoredWord pairs a word with its strategy score.
type ScoredWord struct {
	Word  string
	Score float64
}

// TopN returns the top n ScoredWords, or all if there are fewer than n.
func TopN(scored []ScoredWord, n int) []ScoredWord {
	if n <= 0 || len(scored) == 0 {
		return nil
	}
	if n >= len(scored) {
		result := make([]ScoredWord, len(scored))
		copy(result, scored)
		return result
	}
	result := make([]ScoredWord, n)
	copy(result, scored[:n])
	return result
}

// minInt returns the minimum of two integers.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Ensure math import is used.
var _ = math.Log2
