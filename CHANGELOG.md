# Changelog

All notable user-facing changes to Learnerd are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and version numbers follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Resume an unfinished exam attempt from Exam History, picking up at the first unanswered question with any time limit still counting down. Attempts whose time limit passed while the app was closed are finalized as expired automatically when opened.
- The `?` help panel now shows a full explanation for every key on the current screen instead of repeating the compact footer.
- Manage Questions and Manage Subjects now show `e` (edit) and `a`/`r` (archive/restore) in their help footers; these actions already worked but were not previously listed there.

### Changed

- A subject can now only be archived once none of its questions are active, so a restored subject never silently exposes questions the user never chose to bring back.
- Exam History and exam review now label a finished attempt `completed` instead of `manual`.
- The `tab` key hint on the Subjects and Questions screens now reflects the destination list ("archived" or "active") instead of always showing "archived".

### Fixed

- Status and error banners (for example "Subject saved.") no longer stay on screen indefinitely; they now clear on the next action instead of persisting until the application is closed.

## [0.1.2] - 2026-08-06

### Added

- `--version` flag to print the build version.
- `--help` output for `learnerd` and `learnerd seed` now documents the `LEARNERD_DATA_DIR` and `LEARNERD_DEBUG` environment variables.
- Project governance and contribution documentation: `CONTRIBUTING.md`, `SECURITY.md`, `CODE_OF_CONDUCT.md`, issue templates, and a pull request template.
- Dependabot configuration to keep GitHub Actions up to date, and an expanded CI workflow that adds linting alongside build and test.

### Fixed

- The subject editor form no longer picks up field widths meant for the question form when the window is resized.

## [0.1.1] - 2026-08-06

Initial release.

### Added

- Local terminal application for building multiple-choice question banks and taking timed practice exams, with no account and no network service.
- Subject management: create, edit, archive, and restore subjects with case-insensitive unique names.
- Question management: create, edit, archive, restore, filter, search, and preview questions with dynamic answer options.
- Exam generation for a single subject with configurable question count and time limit, optional question and option randomization, and an untimed option.
- Exam-taking flow: answer, move between questions, use a question navigator, submit early, or finish automatically on expiry.
- Results review showing the configured time limit, elapsed time, and every answer from an immutable snapshot of the exam.
- Exam history for browsing and reviewing past attempts.
- `learnerd seed` command to populate a data directory with sample subjects and questions, refusing to touch existing data unless `--force` is passed.
- Local JSON storage with atomic writes and an OS-appropriate default data directory.
- Cross-platform build tooling (`make build-all`, `make build-linux`, `make build-macos`, `make build-windows`) and GoReleaser configuration for versioned release archives.
- CI workflow running build and test on every push.
- MIT license.

[Unreleased]: https://github.com/frtasoniero/learnerd/compare/v0.1.2...HEAD
[0.1.2]: https://github.com/frtasoniero/learnerd/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/frtasoniero/learnerd/releases/tag/v0.1.1
