# Contributing to Learnerd

Learnerd is a local terminal application for building multiple-choice question banks and taking practice exams. Contributions should preserve its local-first design, deterministic domain rules, and straightforward terminal workflow.

## Development Setup

Learnerd requires Go 1.26 or later.

```bash
git clone https://github.com/frtasoniero/learnerd.git
cd learnerd
make build
./learnerd --version
```

Run the application from source with `make run`, or create isolated sample data with:

```bash
go run ./cmd/learnerd seed --data-dir /tmp/learnerd-data
go run ./cmd/learnerd --data-dir /tmp/learnerd-data
```

## Project Boundaries

- Keep entities and validation rules in `internal/domain` independent of storage and rendering.
- Route storage-backed workflows through `internal/service`.
- Keep JSON persistence concerns in `internal/storage` and preserve its atomic-write behavior.
- Use Bubble Tea commands for TUI work that accesses services or storage.
- Preserve immutable question snapshots in completed attempts.

## Tests And Checks

Add focused tests for behavior changes. Tests use the standard library, table-driven cases where they clarify variants, temporary directories for filesystem state, and deterministic clocks/randomizers for time or shuffle behavior.

Before opening a pull request, run:

```bash
make fmt-check
make test
make vet
make lint
make vulncheck
make coverage-check
make build
```

The repository enforces at least 80% total Go statement coverage. Avoid brittle terminal snapshots; for Bubble Tea behavior, assert state transitions and produced messages or commands.

## Pull Requests

Keep each pull request focused. Describe the user-visible behavior, explain any persistence or compatibility implications, include tests, and update documentation or the changelog when a user-facing change warrants it. The pull request template captures the required checklist.

For security-sensitive issues, follow the private reporting instructions in [SECURITY.md](SECURITY.md) instead of opening a public issue.