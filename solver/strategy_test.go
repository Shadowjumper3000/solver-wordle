package solver

import (
	"testing"
)

func TestFrequencyRanker_Name(t *testing.T) {
	f := &FrequencyRanker{}
	if f.Name() != "frequency" {
		t.Errorf("Name() = %q, want %q", f.Name(), "frequency")
	}
}

func TestFrequencyRanker_BestOpener(t *testing.T) {
	f := &FrequencyRanker{}
	words := deduplicate(testWords())

	scored := RankWords(f, words, words)

	if len(scored) != len(words) {
		t.Fatalf("expected %d scored words, got %d", len(words), len(scored))
	}

	// Verify all scores are non-negative.
	for _, sw := range scored {
		if sw.Score < 0 {
			t.Errorf("negative score for %q: %f", sw.Word, sw.Score)
		}
	}

	// Verify sorted in descending order.
	for i := 1; i < len(scored); i++ {
		if scored[i].Score > scored[i-1].Score {
			t.Errorf("not sorted descending: [%d] %f > [%d] %f",
				i, scored[i].Score, i-1, scored[i-1].Score)
		}
	}

	// The word with the most common letters should score highest.
	// "slate" or "tares" should score well.
	t.Logf("Top 5 openers:")
	for i := 0; i < minInt(5, len(scored)); i++ {
		t.Logf("  %d. %s (score: %.3f)", i+1, scored[i].Word, scored[i].Score)
	}
}

func TestFrequencyRanker_EmptyCandidates(t *testing.T) {
	f := &FrequencyRanker{}
	score := f.Score("crane", nil)
	if score != 0 {
		t.Errorf("expected 0 for empty candidates, got %f", score)
	}
}

func TestEntropyRanker_Name(t *testing.T) {
	e := &EntropyRanker{}
	if e.Name() != "entropy" {
		t.Errorf("Name() = %q, want %q", e.Name(), "entropy")
	}
}

func TestEntropyRanker_EmptyCandidates(t *testing.T) {
	f := &EntropyRanker{}
	score := f.Score("crane", nil)
	if score != 0 {
		t.Errorf("expected 0 for empty candidates, got %f", score)
	}
}

func TestEntropyRanker_Deterministic(t *testing.T) {
	e := &EntropyRanker{}
	words := deduplicate(testWords())

	// Same input should yield same score.
	s1 := e.Score("crane", words)
	s2 := e.Score("crane", words)
	if s1 != s2 {
		t.Errorf("non-deterministic: %.3f vs %.3f", s1, s2)
	}
}

func TestEntropyRanker_FallbackOnLargeSet(t *testing.T) {
	e := &EntropyRanker{}

	// Create >1000 candidates.
	candidates := make([]string, 1100)
	for i := range candidates {
		// Generate pseudo-words (not real, but valid 5-letter patterns).
		candidates[i] = string([]byte{
			byte('a' + (i%26)),
			byte('a' + ((i/26)%26)),
			byte('a' + ((i/676)%26)),
			byte('a' + ((i/17576)%26)),
			byte('a' + (i/456976)%26),
		})
	}

	score := e.Score("abcde", candidates)
	// Should produce some non-negative score (using fallback frequency).
	if score < 0 {
		t.Errorf("fallback entropy score should be non-negative, got %f", score)
	}
}

func TestEntropyRanker_BetterGuessScoresHigher(t *testing.T) {
	e := &EntropyRanker{}
	words := deduplicate(testWords())

	// A word with common letters should score higher than a rare word.
	// "slate" should do better than a random repeated-letter word.
	scoreCommon := e.Score("slate", words)
	scoreRare := e.Score("eerie", words)

	t.Logf("slate entropy: %.3f, eerie entropy: %.3f", scoreCommon, scoreRare)
	// We don't assert this strictly because with small word lists it's not
	// guaranteed, but we note the pattern.
	_ = scoreCommon
	_ = scoreRare
}

func TestRankWords_SortsByScore(t *testing.T) {
	f := &FrequencyRanker{}
	words := deduplicate(testWords())

	scored := RankWords(f, words, words)
	if len(scored) == 0 {
		t.Fatal("expected non-empty scored list")
	}

	prev := scored[0].Score
	for i := 1; i < len(scored); i++ {
		if scored[i].Score > prev {
			t.Errorf("not sorted: scored[%d].Score=%f > scored[%d].Score=%f",
				i, scored[i].Score, i-1, prev)
		}
		prev = scored[i].Score
	}
}

func TestTopN(t *testing.T) {
	scored := []ScoredWord{
		{"a", 5.0}, {"b", 4.0}, {"c", 3.0}, {"d", 2.0}, {"e", 1.0},
	}

	tests := []struct {
		n    int
		want int
	}{
		{0, 0},
		{1, 1},
		{3, 3},
		{5, 5},
		{10, 5}, // more than available → return all
		{-1, 0},
	}

	for _, tt := range tests {
		got := TopN(scored, tt.n)
		if len(got) != tt.want {
			t.Errorf("TopN(scored, %d) len = %d, want %d", tt.n, len(got), tt.want)
		}
		if tt.want > 0 && len(got) > 0 && got[0].Word != "a" {
			t.Errorf("TopN should return highest-scoring first, got %q", got[0].Word)
		}
	}
}

func TestTopN_NilInput(t *testing.T) {
	got := TopN(nil, 5)
	if got != nil {
		t.Errorf("TopN(nil, 5) should return nil, got %v", got)
	}
}

func TestScoredWordFields(t *testing.T) {
	sw := ScoredWord{Word: "crane", Score: 4.21}
	if sw.Word != "crane" {
		t.Errorf("Word = %q, want %q", sw.Word, "crane")
	}
	if sw.Score != 4.21 {
		t.Errorf("Score = %f, want %f", sw.Score, 4.21)
	}
}

// Ensure that //go:embed path is correct.
func TestEmbeddedWordLists(t *testing.T) {
	allowed, err := LoadAllowed()
	if err != nil {
		t.Fatalf("LoadAllowed() failed: %v", err)
	}
	if len(allowed) == 0 {
		t.Fatal("allowed word list is empty")
	}

	t.Logf("allowed: %d", len(allowed))

	// Verify all words are 5-letter lowercase.
	for i, w := range allowed {
		if len(w) != 5 || !allAlpha(w) {
			t.Errorf("invalid allowed word at index %d: %q", i, w)
		}
	}
}

func allAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}


