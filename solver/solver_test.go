package solver

import (
	"testing"

	"github.com/dahoe/solver-wordle/pattern"
)

// testWords returns a small, curated word list for fast tests covering all
// edge cases (duplicate letters, common patterns, etc.).
func testWords() []string {
	return []string{
		"speed", "spend", "spelt", "crane", "crank", "crust",
		"aback", "abbey", "abhor", "abide", "abler", "abled",
		"llama", "llano", "banal", "banal", "arise", "raise",
		"slate", "slats", "eerie", "otter", "robot", "peeps",
		"tests", "toast", "taser", "tares", "tears",
	}
}

// deduplicate removes duplicate entries from a string slice.
func deduplicate(words []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(words))
	for _, w := range words {
		if !seen[w] {
			seen[w] = true
			result = append(result, w)
		}
	}
	return result
}

// newTestSolver creates a solver with the small test word list.
func newTestSolver(t *testing.T) *Solver {
	t.Helper()
	return newSolverWithWords(deduplicate(testWords()))
}

// newSolverWithWords creates a solver with the given word list (helper for benchmarks).
func newSolverWithWords(words []string) *Solver {
	s, err := New(WithWordLists(words))
	if err != nil {
		panic(err)
	}
	return s
}

// Convenience helpers for creating constraints with keyed fields.
func cCorrect(pos int, letter byte) pattern.Constraint {
	return pattern.Constraint{Position: pos, Letter: letter, Status: pattern.Correct}
}
func cPresent(pos int, letter byte) pattern.Constraint {
	return pattern.Constraint{Position: pos, Letter: letter, Status: pattern.Present}
}
func cAbsent(letter byte) pattern.Constraint {
	return pattern.Constraint{Position: 0, Letter: letter, Status: pattern.Absent}
}
func cAbsentPos(pos int, letter byte) pattern.Constraint {
	return pattern.Constraint{Position: pos, Letter: letter, Status: pattern.Absent}
}

func TestNew_CandidatesLength(t *testing.T) {
	s := newTestSolver(t)
	expected := len(deduplicate(testWords()))
	if got := len(s.Candidates()); got != expected {
		t.Errorf("Candidates() length = %d, want %d", got, expected)
	}
}

func TestNew_DefaultStrategy(t *testing.T) {
	s := newTestSolver(t)
	if s.strategy == nil {
		t.Fatal("strategy should not be nil")
	}
	if s.strategy.Name() != "frequency" {
		t.Errorf("default strategy = %q, want %q", s.strategy.Name(), "frequency")
	}
}

func TestNew_WithStrategy(t *testing.T) {
	words := deduplicate(testWords())
	s, err := New(WithWordLists(words), WithStrategy(&EntropyRanker{}))
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	if s.strategy.Name() != "entropy" {
		t.Errorf("strategy = %q, want %q", s.strategy.Name(), "entropy")
	}
}

func TestFilter_ProgressiveNarrowing(t *testing.T) {
	s := newTestSolver(t)
	initialCount := len(s.Candidates())

	// Round 1: first letter 's'
	r1 := s.Filter([]pattern.Constraint{cCorrect(0, 's')})
	if len(r1) >= initialCount {
		t.Errorf("Round 1: expected fewer candidates, got %d (initial %d)", len(r1), initialCount)
	}
	t.Logf("After S@0=green: %d candidates", len(r1))

	// Round 2: position 4 = 't'
	r2 := s.Filter([]pattern.Constraint{cCorrect(4, 't')})
	if len(r2) > len(r1) {
		t.Errorf("Round 2: expected no more candidates than round 1, got %d vs %d", len(r2), len(r1))
	}
	t.Logf("After T@4=green: %d candidates", len(r2))
}

func TestFilter_KnownSolution(t *testing.T) {
	s := newTestSolver(t)

	// Constrain to uniquely identify "speed"
	constraints := []pattern.Constraint{
		cCorrect(0, 's'),
		cCorrect(1, 'p'),
		cCorrect(2, 'e'),
		cCorrect(3, 'e'),
		cCorrect(4, 'd'),
	}
	result := s.Filter(constraints)
	if len(result) != 1 {
		t.Errorf("expected 1 candidate for 'speed' constraints, got %d: %v", len(result), result)
	} else if result[0] != "speed" {
		t.Errorf("expected 'speed', got %q", result[0])
	}
}

func TestFilter_NoMatch(t *testing.T) {
	s := newTestSolver(t)

	constraints := []pattern.Constraint{
		cCorrect(0, 'z'),
		cCorrect(1, 'q'),
		cCorrect(2, 'x'),
	}
	result := s.Filter(constraints)
	if len(result) != 0 {
		t.Errorf("expected 0 candidates, got %d: %v", len(result), result)
	}
}

func TestFilter_EmptyConstraints(t *testing.T) {
	s := newTestSolver(t)
	initial := len(s.Candidates())
	result := s.Filter(nil)
	if len(result) != initial {
		t.Errorf("empty constraints should not change candidates: got %d, want %d", len(result), initial)
	}
}

func TestFilter_MultipleRoundsAccuracy(t *testing.T) {
	s := newTestSolver(t)

	// After round 1: C@0=green, R@1=green, A@2=green
	r1 := s.Filter([]pattern.Constraint{
		cCorrect(0, 'c'),
		cCorrect(1, 'r'),
		cCorrect(2, 'a'),
	})
	t.Logf("After CRA: %v", r1)

	// Should include crane
	for _, w := range []string{"crane"} {
		found := false
		for _, c := range r1 {
			if c == w {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected %q in candidates after CRA constraints, got %v", w, r1)
		}
	}

	// Round 2: E@3=yellow (E is present but not at pos 3; E is at pos 4 in crane)
	r2 := s.Filter([]pattern.Constraint{cPresent(3, 'e')})
	t.Logf("After E@3=yellow: %v", r2)

	// Should include crane
	found := false
	for _, c := range r2 {
		if c == "crane" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected 'crane' in candidates after CRA+E@3=yellow, got %v", r2)
	}
}

func TestFilter_MultiRoundLetterReuse(t *testing.T) {
	// This tests the bug where yellow from round 1 is incorrectly rejected
	// because green from round 2 consumed the letter count.
	// "chute" (c-h-u-t-e) should survive:
	//   Round 1: "adieu" → xxxyy (E+yellow@3, U+yellow@4)
	//   Round 2: "reuse" → xxgxg (U+green@2, E+green@4)
	//
	// We need a word list that includes "chute" plus enough words to form
	// a valid candidate set.
	words := []string{
		"chute", "churn", "chump", "chums", "chunk",
		"adieu", "reuse", "abuse", "amuse", "cause",
		"crust", "crane", "slate", "slats", "toast",
	}
	s := newSolverWithWords(deduplicate(words))

	// Round 1: adieu → xxxyy (A=gray, D=gray, I=gray, E=yellow@3, U=yellow@4)
	r1 := s.Filter([]pattern.Constraint{
		cAbsent('a'), cAbsent('d'), cAbsent('i'),
		cPresent(3, 'e'), cPresent(4, 'u'),
	})
	if len(r1) == 0 {
		t.Fatal("round 1 eliminated all candidates")
	}
	t.Logf("After round 1: %v", r1)

	// Round 2: reuse → xxgxg (R=gray, S=gray, E=gray@1, U=green@2, E=green@4)
	r2 := s.Filter([]pattern.Constraint{
		cAbsent('r'), cAbsent('s'),
		cAbsentPos(1, 'e'), // E gray at pos 1
		cCorrect(2, 'u'),   // U green at pos 2
		cCorrect(4, 'e'),   // E green at pos 4
	})
	if len(r2) == 0 {
		t.Error("BUG: round 2 eliminated all candidates — cross-round letter count bleed")
	}
	t.Logf("After round 2: %v", r2)

	// Verify "chute" is in the results.
	found := false
	for _, w := range r2 {
		if w == "chute" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected 'chute' to survive both rounds")
	}
}

func TestFilter_ReturnsCopy(t *testing.T) {
	s := newTestSolver(t)
	result := s.Filter([]pattern.Constraint{cCorrect(0, 's')})

	// Mutate the returned slice.
	if len(result) > 0 {
		result[0] = "xxxxx"
	}

	// Verify internal candidates are unchanged.
	internal := s.Candidates()
	if len(internal) > 0 && internal[0] == "xxxxx" {
		t.Error("mutating returned slice affected internal candidates")
	}
}

func TestSuggest_ReturnsTopN(t *testing.T) {
	s := newTestSolver(t)

	// Filter to narrow down
	s.Filter([]pattern.Constraint{cCorrect(0, 's')})

	suggestions := s.Suggest(5)
	if len(suggestions) > 5 {
		t.Errorf("Suggest(5) returned %d items, want ≤ 5", len(suggestions))
	}
	for _, sw := range suggestions {
		if sw.Word == "" {
			t.Error("empty word in suggestions")
		}
	}
}

func TestSuggest_ScoresAreDescending(t *testing.T) {
	s := newTestSolver(t)

	// Narrow to few candidates for reliable scoring.
	s.Filter([]pattern.Constraint{cCorrect(0, 's')})

	suggestions := s.Suggest(10)
	for i := 1; i < len(suggestions); i++ {
		if suggestions[i].Score > suggestions[i-1].Score {
			t.Errorf("suggestions not sorted descending: [%d]=%f > [%d]=%f",
				i, suggestions[i].Score, i-1, suggestions[i-1].Score)
		}
	}
}

func TestSuggest_ReturnsAllWhenFew(t *testing.T) {
	s := newTestSolver(t)

	// Narrow to very few candidates.
	s.Filter([]pattern.Constraint{
		cCorrect(0, 's'),
		cCorrect(1, 'p'),
		cCorrect(2, 'e'),
		cCorrect(3, 'e'),
	})

	count := len(s.Candidates())
	suggestions := s.Suggest(100) // request more than exist

	if len(suggestions) != count {
		t.Errorf("Suggest(100) returned %d items, want %d (all candidates)", len(suggestions), count)
	}
}

func TestSuggest_EmptyCandidates(t *testing.T) {
	s := newTestSolver(t)
	s.Filter([]pattern.Constraint{
		cCorrect(0, 'z'),
		cCorrect(1, 'q'),
	})
	suggestions := s.Suggest(10)
	if suggestions != nil {
		t.Errorf("expected nil suggestions for empty candidates, got %v", suggestions)
	}
}

func TestSuggest_NegativeN(t *testing.T) {
	s := newTestSolver(t)
	suggestions := s.Suggest(-1)
	if suggestions != nil {
		t.Errorf("Suggest(-1) should return nil, got %v", suggestions)
	}
}

func TestReset_ClearsState(t *testing.T) {
	s := newTestSolver(t)
	originalCount := len(s.Candidates())

	s.Filter([]pattern.Constraint{cCorrect(0, 's')})
	if len(s.Candidates()) >= originalCount {
		t.Fatal("filter should have narrowed candidates")
	}

	s.Reset()
	if len(s.Candidates()) != originalCount {
		t.Errorf("Reset: got %d candidates, want %d", len(s.Candidates()), originalCount)
	}
	if len(s.Constraints()) != 0 {
		t.Errorf("Reset: constraints should be empty, got %d", len(s.Constraints()))
	}
	if s.RoundCount() != 0 {
		t.Errorf("Reset: round count should be 0, got %d", s.RoundCount())
	}
}

func TestReset_OnFreshSolver(t *testing.T) {
	s := newTestSolver(t)
	originalCount := len(s.Candidates())
	s.Reset()
	if len(s.Candidates()) != originalCount {
		t.Errorf("Reset on fresh solver changed candidate count: %d -> %d", originalCount, len(s.Candidates()))
	}
}

func TestConstraints(t *testing.T) {
	s := newTestSolver(t)

	c1 := cCorrect(0, 's')
	c2 := cCorrect(1, 'p')
	s.Filter([]pattern.Constraint{c1, c2})

	constraints := s.Constraints()
	if len(constraints) != 2 {
		t.Fatalf("expected 2 constraints, got %d", len(constraints))
	}

	// Verify it's a copy.
	constraints[0] = pattern.Constraint{Position: 0, Letter: 'z', Status: pattern.Absent}
	internal := s.Constraints()
	if internal[0].Letter == 'z' {
		t.Error("mutating returned constraints slice affected internal state")
	}
}

func TestUndo(t *testing.T) {
	s := newTestSolver(t)

	// Round 1.
	s.Filter([]pattern.Constraint{cCorrect(0, 's')})
	count1 := s.CandidatesCount()
	t.Logf("Round 1: %d candidates", count1)

	// Round 2.
	s.Filter([]pattern.Constraint{cCorrect(1, 'p')})
	count2 := s.CandidatesCount()
	t.Logf("Round 2: %d candidates", count2)

	// Undo round 2.
	s.Undo()
	countAfterUndo := s.CandidatesCount()
	if countAfterUndo != count1 {
		t.Errorf("after undo: got %d candidates, want %d", countAfterUndo, count1)
	}
	if s.RoundCount() != 1 {
		t.Errorf("after undo: round count = %d, want 1", s.RoundCount())
	}

	// Undo round 1.
	s.Undo()
	countAfterUndo2 := s.CandidatesCount()
	originalCount := len(deduplicate(testWords()))
	if countAfterUndo2 != originalCount {
		t.Errorf("after 2nd undo: got %d candidates, want %d", countAfterUndo2, originalCount)
	}
	if s.RoundCount() != 0 {
		t.Errorf("after 2nd undo: round count = %d, want 0", s.RoundCount())
	}

	// Undo with no history.
	countAfterUndo3 := s.Undo()
	if countAfterUndo3 != 0 {
		t.Errorf("undo with no history: got %d, want 0", countAfterUndo3)
	}
}

func TestCandidatesCount(t *testing.T) {
	s := newTestSolver(t)
	if got := s.CandidatesCount(); got != len(s.Candidates()) {
		t.Errorf("CandidatesCount() = %d, len(Candidates()) = %d", got, len(s.Candidates()))
	}
}

// TestParseFeedback is a test helper that converts a guess+feedback pattern
// into constraints. Used by tests and potentially by CLI logic.
func TestParseFeedback(t *testing.T) {
	constraints := ParseFeedback("speed", "ggxyg")
	if len(constraints) != 5 {
		t.Fatalf("expected 5 constraints, got %d", len(constraints))
	}

	expected := []struct {
		pos    int
		letter byte
		status pattern.Status
	}{
		{pos: 0, letter: 's', status: pattern.Correct},
		{pos: 1, letter: 'p', status: pattern.Correct},
		{pos: 2, letter: 'e', status: pattern.Absent},
		{pos: 3, letter: 'e', status: pattern.Present},
		{pos: 4, letter: 'd', status: pattern.Correct},
	}

	for i, exp := range expected {
		c := constraints[i]
		if c.Position != exp.pos || c.Letter != exp.letter || c.Status != exp.status {
			t.Errorf("constraint[%d]: got {%d, %c, %v}, want {%d, %c, %v}",
				i, c.Position, c.Letter, c.Status, exp.pos, exp.letter, exp.status)
		}
	}
}

// Benchmarks

func BenchmarkFilter(b *testing.B) {
	words := deduplicate(testWords())
	s := newSolverWithWords(words)
	constraints := []pattern.Constraint{
		cCorrect(0, 's'),
		cPresent(2, 'e'),
		cCorrect(4, 't'),
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.candidates = make([]string, len(s.allowed))
		copy(s.candidates, s.allowed)
		s.constraints = nil
		s.history = nil
		s.Filter(constraints)
	}
}

func BenchmarkSuggestFrequency(b *testing.B) {
	words := deduplicate(testWords())
	s := newSolverWithWords(words)
	s.Filter([]pattern.Constraint{cCorrect(0, 's')})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Suggest(10)
	}
}
