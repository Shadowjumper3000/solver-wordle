package solver

import (
	"github.com/dahoe/solver-wordle/pattern"
)

// Solver holds the word list state and applies constraints to narrow down
// possible solutions. It's safe for sequential use; not safe for concurrent
// access from multiple goroutines.
type Solver struct {
	candidates  []string              // currently possible words (subset of allowed)
	allowed     []string              // full allowed guess list (also the candidate source)
	strategy    Strategy              // current ranking strategy
	constraints []pattern.Constraint  // accumulated constraints
	history     [][]pattern.Constraint // undo stack: each Filter call appends its constraint set
}

// Option is a functional option for configuring a Solver.
type Option func(*Solver)

// WithStrategy sets the ranking strategy for the solver.
func WithStrategy(s Strategy) Option {
	return func(solver *Solver) {
		solver.strategy = s
	}
}

// WithWordLists allows providing a custom word list (useful for testing).
func WithWordLists(allowed []string) Option {
	return func(solver *Solver) {
		solver.allowed = allowed
		solver.candidates = make([]string, len(allowed))
		copy(solver.candidates, allowed)
	}
}

// New creates a Solver with the embedded allowed word list as initial
// candidates. Defaults to FrequencyRanker. Use WithStrategy and WithWordLists
// options for customization.
func New(opts ...Option) (*Solver, error) {
	allowed, err := LoadAllowed()
	if err != nil {
		return nil, err
	}

	s := &Solver{
		allowed:    allowed,
		candidates: make([]string, len(allowed)),
		strategy:   &FrequencyRanker{},
		history:    make([][]pattern.Constraint, 0),
	}
	copy(s.candidates, allowed)

	for _, opt := range opts {
		opt(s)
	}

	return s, nil
}

// Filter applies new constraints and narrows the candidate set.
// Constraints are additive — they accumulate over multiple rounds.
// Returns a COPY of the surviving candidates list; callers may safely
// mutate the returned slice.
//
// Each round's constraints are checked independently to prevent
// letter-count bleed across rounds (e.g., a green from round 2
// consuming count that a yellow from round 1 needs).
func (s *Solver) Filter(newConstraints []pattern.Constraint) []string {
	// Save current state for undo.
	s.history = append(s.history, newConstraints)

	// Accumulate constraints (for the Constraints() accessor).
	s.constraints = append(s.constraints, newConstraints...)

	// Filter candidates — check each round independently.
	filtered := make([]string, 0, len(s.candidates))
	for _, w := range s.candidates {
		if matchesAllRounds(w, s.history) {
			filtered = append(filtered, w)
		}
	}
	s.candidates = filtered

	// Return a copy.
	result := make([]string, len(s.candidates))
	copy(result, s.candidates)
	return result
}

// matchesAllRounds checks a word against each round's constraints independently.
// All rounds must agree — this prevents letter-count bleed across rounds.
func matchesAllRounds(word string, history [][]pattern.Constraint) bool {
	for _, roundConstraints := range history {
		if !pattern.Matches(word, roundConstraints) {
			return false
		}
	}
	return true
}

// Candidates returns a COPY of the current candidate list.
func (s *Solver) Candidates() []string {
	result := make([]string, len(s.candidates))
	copy(result, s.candidates)
	return result
}

// Constraints returns a COPY of the accumulated constraints.
func (s *Solver) Constraints() []pattern.Constraint {
	result := make([]pattern.Constraint, len(s.constraints))
	copy(result, s.constraints)
	return result
}

// RoundCount returns the number of rounds (Filter calls) that have been applied.
func (s *Solver) RoundCount() int {
	return len(s.history)
}

// Suggest returns the top-N best next guesses ranked by the current strategy.
// Special cases:
//   - If candidates ≤ 10, returns all candidates directly (no need to rank
//     against the full allowed list).
//   - If n ≤ 0, returns nil.
//   - If the guess pool is larger than candidates, ranks the full allowed
//     list; otherwise ranks candidates.
func (s *Solver) Suggest(n int) []ScoredWord {
	if n <= 0 || len(s.candidates) == 0 {
		return nil
	}

	// When few candidates remain, just return them all directly.
	if len(s.candidates) <= n || len(s.candidates) <= 10 {
		result := make([]ScoredWord, len(s.candidates))
		// Score is non-zero for display purposes.
		strat := s.strategy
		if strat == nil {
			strat = &FrequencyRanker{}
		}
		for i, w := range s.candidates {
			result[i] = ScoredWord{
				Word:  w,
				Score: strat.Score(w, s.candidates),
			}
		}
		// Sort by score descending.
		SortScoredWords(result)
		if len(result) > n {
			result = result[:n]
		}
		return result
	}

	// Determine guess pool: the allowed list.
	guessPool := s.allowed

	// For EntropyRanker, allows restricting guesses to a custom pool.
	if e, ok := s.strategy.(*EntropyRanker); ok {
		if e.GuessPool != nil && len(e.GuessPool) > 0 {
			guessPool = e.GuessPool
		}
	}

	scored := RankWords(s.strategy, guessPool, s.candidates)
	return TopN(scored, n)
}

// SortScoredWords sorts a slice of ScoredWords in descending score order.
func SortScoredWords(words []ScoredWord) {
	for i := 0; i < len(words); i++ {
		for j := i + 1; j < len(words); j++ {
			if words[j].Score > words[i].Score {
				words[i], words[j] = words[j], words[i]
			}
		}
	}
}

// Reset clears all constraints and restores the full allowed list.
func (s *Solver) Reset() {
	s.constraints = nil
	s.history = nil
	s.candidates = make([]string, len(s.allowed))
	copy(s.candidates, s.allowed)
}

// Undo removes the last set of constraints and re-filters from the remaining
// history. Returns the restored candidate count, or 0 if there is nothing
// to undo.
func (s *Solver) Undo() int {
	if len(s.history) == 0 {
		return 0
	}

	// Pop the last constraint set.
	s.history = s.history[:len(s.history)-1]

	// Rebuild constraints from remaining history (for the Constraints() accessor).
	s.constraints = make([]pattern.Constraint, 0)
	for _, constraintSet := range s.history {
		s.constraints = append(s.constraints, constraintSet...)
	}

	// Re-filter from the full allowed list using per-round checking.
	s.candidates = make([]string, 0, len(s.allowed))
	for _, w := range s.allowed {
		if matchesAllRounds(w, s.history) {
			s.candidates = append(s.candidates, w)
		}
	}
	return len(s.candidates)
}

// CandidatesCount returns the number of remaining candidates without copying.
func (s *Solver) CandidatesCount() int {
	return len(s.candidates)
}

// ParseFeedback converts a guess word and feedback pattern string into
// constraints. feedback is 5 chars: g=green, y=yellow, x or -=gray.
// Case-insensitive. Returns nil if the feedback is invalid.
func ParseFeedback(guess, feedback string) []pattern.Constraint {
	p, err := pattern.ParsePattern(feedback)
	if err != nil {
		return nil
	}
	if len(guess) != 5 {
		return nil
	}
	constraints := make([]pattern.Constraint, 5)
	for i := 0; i < 5; i++ {
		constraints[i] = pattern.Constraint{
			Position: i,
			Letter:   guess[i],
			Status:   p[i],
		}
	}
	return constraints
}
