# Contributing to APIdapter

Thank you for helping improve APIdapter. The project is currently implementing its v0.1.0 Raycast vertical slice, so changes should stay within the public product scope described in `README.md` and accepted GitHub issues.

## Before You Start

- Read `README.md` for product capabilities, the initial compatibility target, and explicit non-goals.
- Read `AGENTS.md` for repository conventions and verification expectations.
- Search existing issues before proposing a new capability or compatibility profile.
- Do not include API keys, user prompts, proprietary code, or unredacted traffic captures.

For a substantial new client, model family, stateful transform, dependency, or protocol surface, open a design issue before implementation.

## Development Workflow

The repository uses Go 1.24 or newer and the standard-library toolchain. Run the full verification loop before opening a pull request:

```bash
gofmt -w .
go vet ./...
go test ./...
go test -race ./...
```

The release artifact build can be checked with:

```bash
./scripts/build-release.sh v0.1.0
```

Live-provider tests must remain opt-in and must require explicit credentials. Default tests use deterministic, sanitized fixtures.

CI runs on pushes and pull requests. Releases are tag-driven: only push a `v*` tag after the documented live Raycast tool-loop verification passes. The release workflow uses the repository-scoped `GITHUB_TOKEN` with only `contents: write` permission and does not require a long-lived release secret.

## Compatibility Contributions

A compatibility change should include:

- the affected client, model, provider, and API shape;
- a minimal sanitized reproduction;
- expected and observed wire behavior;
- deterministic request, response, or streaming fixtures;
- tests covering successful behavior and relevant failure modes;
- an update to the compatibility matrix when one exists.

Prefer declarative profile changes when possible. Stateful or protocol-level behavior must use explicit, versioned runtime modules rather than hidden client-specific branches.

## Commits and Pull Requests

Use concise, imperative commit subjects such as `Add DeepSeek tool replay fixture`. Keep unrelated changes separate.

Pull requests should describe the problem, scope, compatibility impact, verification performed, and any security or privacy implications. Draft pull requests are welcome for early design feedback.
