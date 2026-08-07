# Learnerd

[![CI](https://github.com/frtasoniero/learnerd/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/frtasoniero/learnerd/actions/workflows/ci.yml) [![Go version](https://img.shields.io/github/go-mod/go-version/frtasoniero/learnerd)](https://go.dev/) [![Latest release](https://img.shields.io/github/v/release/frtasoniero/learnerd)](https://github.com/frtasoniero/learnerd/releases) [![License](https://img.shields.io/github/license/frtasoniero/learnerd)](LICENSE)

Learnerd is a local terminal application for building multiple-choice question banks and taking timed practice exams. It stores data on your machine, requires no account, and has no network service or authentication layer.

## Demo

```text
LEARNERD  Home

Active subjects: 3  Active questions: 9  Completed exams: 2

> Take exam
  Manage questions
  Manage subjects
  Exam history
  Quit
```

## Quick Start

Create an isolated sample question bank, then launch Learnerd against it:

```bash
learnerd seed --data-dir ./learnerd-data
learnerd --data-dir ./learnerd-data
```

Select **Take exam**, choose a subject and time limit, then press `s` to begin. The sample data is safe to inspect and modify because it is stored only in `./learnerd-data`.

## Installation

### Prebuilt Binaries

Download the archive for your operating system and architecture from the [GitHub Releases page](https://github.com/frtasoniero/learnerd/releases). Each release provides Linux, macOS, and Windows binaries with SHA-256 checksums.

On Linux or macOS, extract the matching archive and place the binary on your `PATH`:

```bash
tar -xzf learnerd_vX.Y.Z_linux_amd64.tar.gz
install -m 0755 learnerd "$HOME/.local/bin/learnerd"
learnerd --version
```

Download `checksums.txt` with the archive and verify it before installing:

```bash
sha256sum --ignore-missing -c checksums.txt
```

On macOS, use `shasum -a 256 -c checksums.txt` instead. On Windows, extract the `.zip` archive and verify its checksum with `Get-FileHash` before adding `learnerd.exe` to your `PATH`.

### From Source

Learnerd requires Go 1.26 or later. Install the latest tagged version with:

```bash
go install github.com/frtasoniero/learnerd/cmd/learnerd@latest
learnerd --version
```

## Configuration

| Purpose | Flag | Environment variable | Default |
| --- | --- | --- | --- |
| Persistent data directory | `--data-dir DIR` | `LEARNERD_DATA_DIR` | OS-specific data directory |
| Debug logging to stderr | `--debug` | `LEARNERD_DEBUG=1`, `true`, or `yes` | Disabled |
| Print build version | `--version` | None | `dev` for source builds |

Explicit flags take precedence over environment values. Run `learnerd --help` or `learnerd seed --help` for command-specific usage.

## Features

- Create, edit, archive, and restore subjects. Subject names are unique case-insensitively, including archived subjects. A subject can only be archived once none of its questions are active.
- Create, edit, archive, restore, filter, search, and preview questions. Restoring a question requires its subject to be active first.
- Maintain dynamic question options with one stable correct answer.
- Generate one-subject exams with one-question or five-step question counts, time limits selected in five-minute increments, optional question and option randomization, and an untimed option.
- Change answers, move between questions, use a navigator, submit early, or finish automatically on expiry.
- Resume an unfinished exam from Exam History, picking up at the first unanswered question with any time limit still counting down; attempts whose time limit passed while the app was closed are finalized as expired automatically.
- Review each completed exam, including its time limit, elapsed time, and every answer from immutable question snapshots.
- Inspect, open, and review previous attempts while persisting all application data locally.
- Add guarded sample data with `learnerd seed`.
- Press `?` on any screen for a full explanation of every available key, not just a compact reminder.

## Build From Source

```bash
make build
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
learnerd-linux-arm64
learnerd-darwin-amd64
learnerd-darwin-arm64
learnerd-windows-amd64.exe
```

Use `make build-linux`, `make build-macos`, or `make build-windows` to build one platform. The Linux and macOS targets produce `amd64` and `arm64` binaries; the Windows target produces an `amd64` `.exe`. `make build` creates an executable for the current platform, and `make clean` removes generated executables.

For release-style archives and SHA-256 checksums, install [GoReleaser](https://goreleaser.com/install/) and run:

```bash
make release-check
make release-snapshot
```

`release-snapshot` verifies the module, tests, and static analysis before creating versioned archives in `dist/`; it does not create a GitHub release.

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
settings.json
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

Global navigation uses arrow keys or `j` and `k`, `enter` to select, `esc` to go back, `?` for contextual help, `q` to quit when not editing text, and `ctrl+c` to quit safely. The **Settings** screen lets you choose between the **Blue (Default)**, **Dracula**, **Nord**, **Catppuccin**, and **Gruvbox** themes.

Subject and question management use `n` for new, `e` for edit, `a` for archive, `r` for restore in archived views, and `tab` to switch active and archived lists. Question management additionally uses `f` to cycle subject filters, `/` to search, `h` and `l` or left and right arrows to change pages, and `enter` to preview a complete question.

New Exam uses `tab` and `shift+tab` to select setup rows. Use left and right arrows to choose the subject, change the question count between `1` and increments of five, or change the time limit in increments of five minutes. Question counts are limited by the selected subject's active questions; a time limit of `0` is untimed. Use the space bar to toggle question or option randomization, `s` to begin, and `esc` to return home.

Forms use `tab` and `shift+tab` to move fields, `ctrl+s` to save, and `esc` to cancel. Question forms use `f2` to add an option, `f3` to remove the final option, and left/right while focused on the selector to choose the subject or correct option.

During an exam, press an option label such as `a` or a number such as `1` to answer; use `n`, `p`, or arrow keys to move; `g` to open the question navigator; `s` to submit; and `?` for the exam help. Correctness is never shown before the exam is finalized. Completed exam reviews show the configured time limit and the time taken and are labeled `completed` or `time expired` depending on how they ended; use left and right arrows to move between answers and `b` or `esc` to return. In Exam History, use up and down arrows to select an attempt and `esc` to return; unfinished attempts are labeled "in progress" and `enter` resumes them where you left off, while finished attempts open in review with `enter`.

## Data Model And Snapshot Rationale

A subject has a stable ID, name, optional description, timestamps, and an archive timestamp. A question has a stable ID, subject ID, statement, options with stable IDs and labels, one correct option, optional explanation, timestamps, and archive state. Questions must have at least two non-empty options and exactly one valid correct option.

Exam attempts contain selected question snapshots, not references that must be resolved against current questions. A snapshot preserves the source question ID, subject information, exact statement, displayed option order, correct option, explanation, and selected answer. This is essential: editing or archiving a question later cannot alter historic scores or the answer review a learner previously saw.

Archiving is always a state change. It never removes questions, subjects, or historical attempts. A subject can only be archived once all of its questions are archived too, so a restored subject never silently exposes questions the user did not choose to bring back; a question, in turn, can only be restored while its subject is active.

An exam attempt is saved as soon as it is created and updated after every answer, so an in-progress attempt survives an application restart. If its deadline passed while unattended, opening it finalizes it as expired instead of resuming it.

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
make fmt-check
make test
make vet
make lint
make coverage
make build
```

Tests cover subject and question validation, archiving (including the active-questions archive guard), scoring, JSON reloads, malformed data, atomic-write outcomes, question generation, archived-question exclusion, option shuffling, remaining-time and expiry behavior, resuming and auto-expiring in-progress attempts, seed safety, and important Bubble Tea transitions.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for development setup, project boundaries, testing expectations, and pull request guidance. Please report vulnerabilities through the private process in [SECURITY.md](SECURITY.md).

## License

Learnerd is distributed under the [MIT License](LICENSE).

## Known Limitations

- The JSON store is intended for one local Learnerd process at a time; it does not coordinate concurrent processes.
- Question option labels support `A` through `Z`; larger option sets use numeric labels.

## Future Improvements

- Add multi-subject exams and richer question tags.
- Add data export/import and backups.
- Add an explicit subject selector to history reporting.
- Add additional accessibility preferences.
