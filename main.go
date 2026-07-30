package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/dahoe/solver-wordle/pattern"
	"github.com/dahoe/solver-wordle/solver"
)

const (
	wordLen         = 5
	defaultTopN     = 10
	defaultStrategy = "frequency"
)

// ANSI color codes.
const (
	colorReset  = "\033[0m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorGray   = "\033[90m"
	colorBold   = "\033[1m"
	colorCyan   = "\033[36m"
)

var (
	greenFlag    = flag.String("green", "", "Green constraints: pos0letter,pos1letter (e.g. 0s,2e)")
	yellowFlag   = flag.String("yellow", "", "Yellow constraints: pos0letter,pos1letter (e.g. 1c,4d)")
	grayFlag     = flag.String("gray", "", "Gray letters: a,b,c (position-independent)")
	topNFlag     = flag.Int("top", defaultTopN, "Number of suggestions to show")
	strategyFlag = flag.String("strategy", defaultStrategy, "Ranking strategy: frequency|entropy")
	interactive  = flag.Bool("i", false, "Interactive mode")
	allWords     = flag.Bool("all", false, "Search allowed guesses too (not just answers)")
	noColor      = flag.Bool("no-color", false, "Disable ANSI colors")
	version      = flag.Bool("version", false, "Show version")
)

func main() {
	flag.Usage = usage
	flag.Parse()

	if *version {
		fmt.Println("solver-wordle v0.1.0")
		return
	}

	// Determine mode.
	if *interactive || (*greenFlag == "" && *yellowFlag == "" && *grayFlag == "") {
		runInteractive()
	} else {
		runOneShot()
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `solver-wordle — Wordle solver CLI

Usage:
  solver-wordle [flags]          Interactive mode (default)
  solver-wordle --green ...      One-shot mode with constraint flags

Flags:
  --green  POSxLETTER,...    Green (correct) constraints (e.g. 0s,2e,4d)
  --yellow POSxLETTER,...    Yellow (present) constraints (e.g. 1r,3a)
  --gray   LETTER,...        Gray (absent) letters (e.g. p,q,x)
  --top    N                 Number of suggestions (default: 10)
  --strategy frequency|entropy  Ranking strategy (default: frequency)
  --all                      Search allowed guesses for suggestions
  --no-color                 Disable ANSI colors
  --i                        Force interactive mode
  --version                  Show version

Examples:
  solver-wordle                                    # Interactive mode
  solver-wordle --green 0c,1r,4e --gray p,q       # One-shot query
  solver-wordle --green 0c --yellow 2a --top 5    # One-shot with top 5
`)
}

// --- Interactive Mode ---

func runInteractive() {
	fmt.Println(colorCyan + "🎯 solver-wordle — Interactive Mode" + colorReset)
	fmt.Println("Commands: :undo | :reset | :help | Ctrl+C to quit")
	fmt.Println()

	s, err := solver.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	// Apply strategy.
	if *strategyFlag == "entropy" {
		s = mustNewWithStrategy(&solver.EntropyRanker{})
	}

	// Suggest hard-coded best opening word.
	if !*noColor {
		fmt.Printf("Suggested opener: %sadieu%s\n\n", colorBold, colorReset)
	} else {
		fmt.Printf("Suggested opener: adieu\n\n")
	}

	// Single scanner for the whole interactive session.
	scanner := bufio.NewScanner(os.Stdin)

	round := 1
	for {
		fmt.Printf("Round %d | %d possible words\n", round, s.CandidatesCount())

		// Show top suggestions.
		showSuggestions(s, defaultTopN)

		// Read guess.
		fmt.Print("\nEnter your guess (or command): ")
		guess := readLine(scanner)
		if guess == "" {
			continue
		}
		guess = strings.ToLower(strings.TrimSpace(guess))

		// Handle commands.
		switch guess {
		case ":undo":
			count := s.Undo()
			if count == 0 {
				fmt.Println("Nothing to undo.")
			} else {
				fmt.Printf("Undone. %d possible words.\n", count)
				round--
				if round < 1 {
					round = 1
				}
			}
			continue
		case ":reset":
			s.Reset()
			round = 1
			fmt.Println("Game reset.")
			continue
		case ":help":
			fmt.Println("Commands:")
			fmt.Println("  :undo  — Undo last constraint set")
			fmt.Println("  :reset — Start a new game")
			fmt.Println("  :help  — Show this help")
			fmt.Println("  Ctrl+C — Quit")
			continue
		}

		// Validate guess.
		if len(guess) != wordLen || !isLowerAlpha(guess) {
			fmt.Fprintln(os.Stderr, "Invalid guess: must be 5 lowercase letters")
			continue
		}

		// Read feedback.
		fmt.Print("Feedback (g=green, y=yellow, x=gray): ")
		feedback := readLine(scanner)
		feedback = strings.ToLower(strings.TrimSpace(feedback))

		if len(feedback) != wordLen {
			fmt.Fprintln(os.Stderr, "Invalid feedback: must be 5 characters (g/y/x/-)")
			continue
		}

		p, err := pattern.ParsePattern(feedback)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Invalid feedback: %v\n", err)
			continue
		}

		// Build constraints from guess + feedback.
		constraints := solver.ParseFeedback(guess, feedback)
		if constraints == nil {
			fmt.Fprintln(os.Stderr, "Failed to parse feedback")
			continue
		}

		// Apply constraints.
		result := s.Filter(constraints)

		// Show colored feedback visualization.
		if !*noColor {
			showColoredFeedback(guess, p)
		}

		// Check win condition.
		if pattern.PatternString(p) == "ggggg" {
			if !*noColor {
				fmt.Printf("\n🎉 %sSolved in %d guesses!%s\n", colorGreen, round, colorReset)
			} else {
				fmt.Printf("\nSolved in %d guesses!\n", round)
			}
			return
		}

		if len(result) == 0 {
			fmt.Fprintln(os.Stderr, "No words match these constraints. Try :undo to fix a mistake.")
			continue
		}

		if len(result) == 1 {
			fmt.Printf("\n🎯 Only 1 word remains!\n")
		}

		round++
		fmt.Println()
	}
}

func readLine(scanner *bufio.Scanner) string {
	if scanner.Scan() {
		return scanner.Text()
	}
	// EOF or error — exit gracefully.
	fmt.Println()
	os.Exit(0)
	return ""
}

func showSuggestions(s *solver.Solver, n int) {
	suggestions := s.Suggest(n)
	if len(suggestions) == 0 {
		fmt.Println(colorGray + "  (no suggestions)" + colorReset)
		return
	}
	fmt.Println("  Top suggestions:")
	for i, sw := range suggestions {
		if *noColor {
			fmt.Printf("    %d. %s (%.2f)\n", i+1, sw.Word, sw.Score)
		} else {
			fmt.Printf("    %s%d.%s %s (%.2f)\n", colorGray, i+1, colorReset, sw.Word, sw.Score)
		}
	}
}

func showColoredFeedback(guess string, p [wordLen]pattern.Status) {
	fmt.Print("  ")
	for i := 0; i < wordLen; i++ {
		letter := string(guess[i])
		switch p[i] {
		case pattern.Correct:
			fmt.Print(colorGreen + strings.ToUpper(letter) + colorReset + " ")
		case pattern.Present:
			fmt.Print(colorYellow + strings.ToUpper(letter) + colorReset + " ")
		default:
			fmt.Print(colorGray + strings.ToUpper(letter) + colorReset + " ")
		}
	}
	fmt.Println()
}

// --- One-Shot Mode ---

func runOneShot() {
	s, err := solver.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	// Apply strategy.
	if *strategyFlag == "entropy" {
		s = mustNewWithStrategy(&solver.EntropyRanker{})
	}

	// Parse constraints from flags.
	constraints := parseFlagConstraints()
	if len(constraints) == 0 {
		fmt.Fprintln(os.Stderr, "No valid constraints provided. Use --help for usage.")
		os.Exit(1)
	}

	// Apply constraints.
	result := s.Filter(constraints)

	if len(result) == 0 {
		fmt.Println("No matching words found.")
		os.Exit(0)
	}

	fmt.Printf("%d possible word(s):\n", len(result))

	suggestions := s.Suggest(*topNFlag)
	if len(suggestions) == 0 {
		// Show all candidates if no ranked suggestions.
		for i, w := range result {
			fmt.Printf("  %d. %s\n", i+1, w)
		}
	} else {
		for i, sw := range suggestions {
			if i >= *topNFlag {
				break
			}
			fmt.Printf("  %d. %s (score: %.2f)\n", i+1, sw.Word, sw.Score)
		}
	}
}

func parseFlagConstraints() []pattern.Constraint {
	var constraints []pattern.Constraint

	// Parse --green: posXletter,posXletter (e.g. 0s,2e,4d).
	if *greenFlag != "" {
		constraints = append(constraints, parsePosConstraints(*greenFlag, pattern.Correct)...)
	}

	// Parse --yellow: posXletter,posXletter.
	if *yellowFlag != "" {
		constraints = append(constraints, parsePosConstraints(*yellowFlag, pattern.Present)...)
	}

	// Parse --gray: letter,letter (position-independent, duplicates allowed).
	if *grayFlag != "" {
		constraints = append(constraints, parseGrayConstraints(*grayFlag)...)
	}

	return constraints
}

func parsePosConstraints(input string, status pattern.Status) []pattern.Constraint {
	var constraints []pattern.Constraint
	parts := strings.Split(input, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if len(part) < 2 {
			continue
		}
		posStr := part[:len(part)-1]
		letter := part[len(part)-1:]

		pos, err := strconv.Atoi(posStr)
		if err != nil || pos < 0 || pos > 4 || len(letter) != 1 || letter[0] < 'a' || letter[0] > 'z' {
			fmt.Fprintf(os.Stderr, "warning: skipping invalid constraint %q\n", part)
			continue
		}
		constraints = append(constraints, pattern.Constraint{
			Position: pos,
			Letter:   letter[0],
			Status:   status,
		})
	}
	return constraints
}

func parseGrayConstraints(input string) []pattern.Constraint {
	var constraints []pattern.Constraint
	parts := strings.Split(input, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if len(part) != 1 || part[0] < 'a' || part[0] > 'z' {
			fmt.Fprintf(os.Stderr, "warning: skipping invalid gray letter %q\n", part)
			continue
		}
		// Gray constraints are position-independent; we add them at position 0.
		// The Matches algorithm handles gray via letter count, not position.
		constraints = append(constraints, pattern.Constraint{
			Position: 0,
			Letter:   part[0],
			Status:   pattern.Absent,
		})
	}
	return constraints
}

// --- Helpers ---

func isLowerAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}

func mustNewWithStrategy(strat solver.Strategy) *solver.Solver {
	s, err := solver.New(solver.WithStrategy(strat))
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	return s
}
