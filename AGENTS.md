# Repository Guidelines

## Project Structure & Module Organization

This public repository contains the APIdapter implementation and public project documentation. Keep public documentation focused on product capabilities, supported configuration, usage, limitations, security expectations, and contribution workflows. Do not add private commercial strategy, partner information, unreleased security findings, or internal long-term planning.

The planned implementation is Go: place executable entry points under `cmd/apidapter/`, non-public runtime code under `internal/`, compatibility profiles under `profiles/`, and public design notes under `docs/`. Keep unit tests beside their packages as `*_test.go`; keep protocol fixtures in package-local `testdata/` directories.

When the Go module is created, document any intentional departure from this layout in the same change.

## Build, Test, and Development Commands

The repository supports Go 1.24 or newer. Use the standard Go entry points:

- `go test ./...` — run the complete test suite.
- `go test -race ./...` — check concurrent runtime behavior.
- `go vet ./...` — run standard static checks.
- `gofmt -w .` — format Go source before review.
- `go run ./cmd/apidapter` — run the local daemon during development.
- `./scripts/build-release.sh v0.1.0` — build macOS arm64 and amd64 binaries plus SHA-256 checksums.

GitHub Actions under `.github/workflows/` mirrors this verification. The release workflow is tag-driven and must not replace the live Raycast tool-loop gate required before a maintainer pushes a `v*` tag.

Use `git status --short` before committing to confirm only intended files are included.

## Coding Style & Naming Conventions

Use `gofmt` for Go. Keep packages small, lowercase, and named for their responsibility. Use `MixedCaps` for exported Go identifiers and short lowercase names for unexported values. Prefer direct, readable code over speculative abstractions. For Markdown and JSON, use UTF-8 and LF line endings.

## Testing Guidelines

Every behavior change should include a test or explain why testing is impractical. Keep default tests deterministic and independent of live providers. Use table-driven tests where they make compatibility cases easier to review. Cover malformed input, interrupted SSE streams, cancellation, tool-call state, and redaction. Live-provider tests must be opt-in and require explicit credentials.

## Commit & Pull Request Guidelines

Write concise, imperative commit subjects such as `Add HTTP adapter validation`, and keep unrelated changes in separate commits. Pull requests should state the problem, summarize the solution, list verification performed, and link relevant issues. Include screenshots or sanitized sample request/response output when behavior is user-visible.

## Security & Configuration

Never commit credentials, tokens, or local environment files. Provide sanitized examples such as `.env.example`, validate configuration at startup, and redact secrets from logs and fixtures.
