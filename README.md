# solver-wordle

A Go CLI tool that solves Wordle puzzles interactively. Provides both an interactive mode for live gameplay assistance and a one-shot constraint query mode.

## Quick Start

```bash
# Build
make build

# Run interactive mode (default)
make run

# One-shot query
./bin/solver-wordle --green 0c,1r,4e --gray p,q

# One-shot with entropy strategy
./bin/solver-wordle --green 0s,1p --strategy entropy
```

## Usage

### Interactive Mode

```
solver-wordle                          # Launch interactive solver
solver-wordle -i                       # Force interactive mode
solver-wordle --strategy entropy -i    # Use entropy ranking
```

Interactive commands:
- **Guess entry**: Type a 5-letter word, then the feedback (`g`=green, `y`=yellow, `x`=gray)
- **`:undo`** — Undo the last constraint set
- **`:reset`** — Start a new game
- **`:help`** — Show available commands
- **Ctrl+C** — Quit

### One-Shot Mode

```bash
solver-wordle --green POSxLETTER,...   # Correct position letters
solver-wordle --yellow POSxLETTER,...  # Present-but-wrong-position letters
solver-wordle --gray LETTER,...        # Absent letters
solver-wordle --top N                  # Number of suggestions (default: 10)
solver-wordle --strategy frequency|entropy  # Ranking strategy
solver-wordle --all                    # Search allowed guesses too
solver-wordle --no-color               # Disable ANSI colors
```

Examples:
```bash
solver-wordle --green 0c,1r,2a,3n,4e              # All greens
solver-wordle --green 0c,1r --yellow 2a --top 5    # Mixed constraints
solver-wordle --gray q,w,e,r,t,y,u,i,o,p           # Many grays
```

## Strategies

- **Frequency** (default): Scores words by letter position frequency across candidates. Fast and effective.
- **Entropy**: Scores words by expected information gain. More optimal but slower; falls back to frequency for large candidate sets.

## Architecture

```
main.go         → CLI entrypoint (interactive + one-shot)
pattern/        → Constraint types, matching algorithm, pattern computation
solver/         → Solver engine (filtering, suggestions, ranking strategies)
  wordlist.go   → Embedded word list (~14,855 allowed words)
  solver.go     → Core solver struct with Filter, Suggest, Undo, Reset
  strategy.go   → Strategy interface + FrequencyRanker + EntropyRanker
```

## Building

```bash
# Build binary
make build                    # Outputs bin/solver-wordle

# Run tests
make test                     # go test -v -cover

# Run race detector
make test-race                # go test -race -v

# Coverage threshold check
make test-coverage-threshold  # Enforce 80%+

# Lint
make lint                     # go vet ./...

# Smoke test
make smoke                    # Build + --help

# Install system-wide
make install                  # go install .
```

## Requirements

- Go 1.23+
- Zero external dependencies (pure stdlib + embed)

## Word Lists

Embedded word list from community-maintained sources:
- Allowed: ~14,855 words (valid guess and solution words)

## License

GPL-3.0 — See [LICENSE](LICENSE)
