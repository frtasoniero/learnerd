# Learnerd

Learnerd is a local terminal application for maintaining a multiple-choice question bank and taking timed practice exams. It uses Bubble Tea, Bubbles, and Lip Gloss; it has no network service or authentication layer.

## Features

- Create, edit, archive, and restore subjects. Subject names are unique case-insensitively, including archived subjects.
- Create, edit, archive, restore, filter, search, and preview questions.
- Maintain dynamic question options with one stable correct answer.
- Generate one-subject exams with question counts and time limits selected in five-step increments, optional question and option randomization, and an untimed option.
- Change answers, move between questions, use a navigator, submit early, or finish automatically on expiry.
- Review each completed exam, including its time limit, elapsed time, and every answer from immutable question snapshots.
- Inspect, open, and review previous attempts while persisting all application data locally.
- Add guarded sample data with `learnerd seed`.

## Requirements

- Go 1.26 or later
- A terminal that supports standard keyboard input and ANSI styling

## Build And Run

```bash
go build ./cmd/learnerd
./learnerd

# Or run directly from source.
go run ./cmd/learnerd

# Choose a storage directory.
go run ./cmd/learnerd --data-dir /tmp/learnerd-data

# Seed a new data directory.
go run ./cmd/learnerd seed --data-dir /tmp/learnerd-data
```

The command also accepts `LEARNERD_DATA_DIR` and `LEARNERD_DEBUG`. The flag takes precedence for data location. Run `learnerd --help` or `learnerd seed --help` for command usage. `seed` refuses to touch a non-empty store unless passed `--force`; force adds sample data but never deletes or overwrites existing records.

## Cross-Platform Builds

Use `make build-all` to create native executables in `dist/`:

```text
learnerd-linux-amd64
learnerd-darwin-amd64
learnerd-darwin-arm64
learnerd-windows-amd64.exe
```

Use `make build-linux`, `make build-macos`, or `make build-windows` to build one platform. The macOS target produces both Intel and Apple Silicon binaries. `make build` creates an executable for the current platform, and `make clean` removes generated executables.

## Storage

Learnerd chooses an operating-system-aware default data directory:

- Linux and other Unix systems: `$XDG_DATA_HOME/learnerd`, or `~/.local/share/learnerd`
- macOS: `~/Library/Application Support/learnerd`
- Windows: `%APPDATA%/learnerd`

It creates the directory as needed and stores three JSON collections:

```text
subjects.json
questions.json
attempts.json
```

Every write serializes JSON to a temporary file, synchronizes it, and atomically renames it into place. Invalid or malformed files are reported as user-facing errors rather than being silently replaced.

## Screens And Controls

```text
LEARNERD  Home

Active subjects: 3  Active questions: 9  Completed exams: 2

> Take exam
  Manage questions
  Manage subjects
  Exam history
  Quit
```

Global navigation uses arrow keys or `j` and `k`, `enter` to select, `esc` to go back, `?` for contextual help, `q` to quit when not editing text, and `ctrl+c` to quit safely.

Subject and question management use `n` for new, `e` for edit, `a` for archive, `r` for restore in archived views, and `tab` to switch active and archived lists. Question management additionally uses `f` to cycle subject filters, `/` to search, `h` and `l` or left and right arrows to change pages, and `enter` to preview a complete question.

New Exam uses `tab` and `shift+tab` to select setup rows. Use left and right arrows to choose the subject, change the question count in increments of five, or change the time limit in increments of five minutes. Question counts are limited by the selected subject's active questions; a time limit of `0` is untimed. Use the space bar to toggle question or option randomization, `s` to begin, and `esc` to return home.

Forms use `tab` and `shift+tab` to move fields, `ctrl+s` to save, and `esc` to cancel. Question forms use `f2` to add an option, `f3` to remove the final option, and left/right while focused on the selector to choose the subject or correct option.

During an exam, press an option label such as `a` or a number such as `1` to answer; use `n`, `p`, or arrow keys to move; `g` to open the question navigator; `s` to submit; and `?` for the exam help. Correctness is never shown before the exam is finalized. Completed exam reviews show the configured time limit and the time taken; use left and right arrows to move between answers and `b` or `esc` to return. In Exam History, use up and down arrows to select an attempt, `enter` to review it, and `esc` to return.

## Data Model And Snapshot Rationale

A subject has a stable ID, name, optional description, timestamps, and an archive timestamp. A question has a stable ID, subject ID, statement, options with stable IDs and labels, one correct option, optional explanation, timestamps, and archive state. Questions must have at least two non-empty options and exactly one valid correct option.

Exam attempts contain selected question snapshots, not references that must be resolved against current questions. A snapshot preserves the source question ID, subject information, exact statement, displayed option order, correct option, explanation, and selected answer. This is essential: editing or archiving a question later cannot alter historic scores or the answer review a learner previously saw.

Archiving is always a state change. It never removes questions, subjects, or historical attempts. An archived subject prevents its active questions from appearing in new exams; restoring it re-enables its active questions.

## Architecture

```text
cmd/learnerd/             command flags, storage location, program startup
internal/domain/          entities, validation, archive lifecycle, scoring
internal/repository/      persistence contracts
internal/storage/         atomic JSON implementation
internal/service/         workflows, random selection, snapshots, timing
internal/tui/             Bubble Tea root model, screens, forms, styling
internal/seed/            optional sample data workflow
```

```mermaid
flowchart LR
  CLI["cmd/learnerd"] --> TUI["internal/tui\nBubble Tea UI"]
  CLI --> Seed["internal/seed\nSample data workflow"]
  TUI --> Service["internal/service\nApplication workflows"]
  Seed --> Service
  Service --> Domain["internal/domain\nEntities and rules"]
  Service --> Repository["internal/repository\nPersistence contracts"]
  Storage["internal/storage\nAtomic JSON store"] -. implements .-> Repository
  Storage --> Data[("subjects.json\nquestions.json\nattempts.json")]
```

The TUI sends all storage-backed work through `tea.Cmd` functions. Domain rules are independent of rendering and storage. The service accepts a clock, randomizer, and ID generator for deterministic testing; production wiring uses a system clock, a seeded random source, and cryptographically random IDs.

## Testing

```bash
gofmt -w .
go test ./...
go vet ./...
go build ./...
```

Tests cover subject and question validation, archiving, scoring, JSON reloads, malformed data, atomic-write outcomes, question generation, archived-question exclusion, option shuffling, remaining-time and expiry behavior, seed safety, and important Bubble Tea transitions.

## Known Limitations

- The JSON store is intended for one local Learnerd process at a time; it does not coordinate concurrent processes.
- In-progress attempts are persisted as answers change, but the current UI does not yet offer an explicit resume-in-progress screen after restart.
- Question option labels support `A` through `Z`; larger option sets use numeric labels.

## Future Improvements

- Add a dedicated resume screen for unfinished attempts.
- Add multi-subject exams and richer question tags.
- Add data export/import and backups.
- Add an explicit subject selector to history reporting.
- Add configurable themes and accessibility preferences.