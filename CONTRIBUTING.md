# Contributing to goshot

Thank you for your interest in contributing to `goshot`!

## Development Setup

Prerequisites on Fedora: Go 1.26+, `gcc`, `gcc-c++`, `cmake`, `make`, `git`, `pkgconf-pkg-config`, and `zlib-devel`.

1. Clone the repository and build the pinned local Tesseract/Leptonica libraries (no system Tesseract headers required):

   ```bash
   git clone https://github.com/qzartec/goshot.git
   cd goshot
   bash scripts/build-tesseract.sh
   bash scripts/build-goshot.sh
   ```

2. To run Go tooling directly against the local prefix:

   ```bash
   . scripts/goshot-env.sh
   gofmt -w .
   go vet ./...
   ```

## Coding & Project Guidelines

- **English-only public text**: All UI labels, CLI help, error messages, documentation, and changelog entries must be written strictly in English.
- **Standalone product descriptions**: Describe `goshot` solely through its own features and architecture without referencing or comparing against other screenshot or screen-recording tools.
- **Formatting**: Format all Go code with `gofmt` and ensure `go vet ./...` reports zero issues. Wrap errors with `%w` and preserve the `goshot:` prefix for CLI errors.
- **Code-only source files**: Keep Go (`*.go`), Python (`helpers/*.py`), and shell (`scripts/*.sh`) source files free of inline comments and docstrings, preserving only mandatory compiler/runtime directives (`//go:build`, `//go:embed`, CGo `#cgo` preambles, and line-1 script shebangs). Explain design rationale in your commit messages, pull request description, or project documentation.
- **Dependencies**: Avoid adding new dependencies unnecessarily. Any new or updated dependency must be reflected in `NOTICE` and `THIRD_PARTY_LICENSES.md`.
- **No external runtime assets overwritten**: Do not delete or overwrite existing icon PNGs under `assets/icons/` unless explicitly part of the change.

## Versioning and Changelog

`goshot` follows [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html) and [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/).

- `VERSION` is the single source of truth for the application version (embedded via `version.go`).
- Document user-facing changes in `CHANGELOG.md` in English under `## [Unreleased]` (or the target version section for release PRs) using `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, and `Security` categories with concrete descriptions.

## Pull Requests

1. Fork the repository and create a topic branch from `main`.
2. Keep changes focused and verify `gofmt`, `go vet ./...`, and `bash scripts/build-goshot.sh`.
3. Fill out the pull request template with a clear summary and verification steps.

## Licensing

By contributing to `goshot`, you agree that your contributions will be licensed under the **Apache License, Version 2.0** (see [LICENSE](LICENSE)).
