# Changelog

## Unreleased — v0.7.0 (in progress)

Architecture refactoring and codebase cleanup. No user-facing feature was
removed. The update checker, update notice, and self-update behavior are
unchanged.

### Changed

- Extract cache encryption, key management, and masked file logging into
  `internal/security`.
- Extract shared helpers and atomic file writes into `internal/util`.
- Extract application name and version constants into `internal/config`.
- Extract release check, checksum verification, and self-update into
  `internal/updater`, with hooks for the startup notice and TUI refresh.
- Move the application entry point to `cmd/wa/main.go`; the root code is now
  `package app`.
- CI builds `./cmd/wa`.

### Tests

- Move updater tests into `internal/updater`.
- Add regression tests for old versions detecting newer releases, GitHub API
  403 with a working release-page redirect, and both update methods failing
  without showing a false notice.

## v0.6.1

- Fix update notice when the GitHub API is rate limited: prefer the public
  `releases/latest` redirect and use the API as fallback.
- Keep the `Update tersedia` notice at the top of the TUI on every start until
  the binary is updated.

## v0.6.0

- Multi-account support with per-account folders and safe legacy migration.
- Contact and group manager, filtered global message search, image previews.
- Linux-only release builds (amd64, arm64).

## Earlier releases

See the GitHub releases page for v0.1.0 through v0.5.0.
