## Summary

Describe the changes in this pull request and why they are needed.

## Related Issues

Closes #

## Verification

- [ ] `gofmt -l .` returns no unformatted files
- [ ] `bash scripts/build-goshot.sh` succeeds
- [ ] `. scripts/goshot-env.sh && go vet ./...` passes
- [ ] `CHANGELOG.md` updated in English under `## [Unreleased]` (or release version)
- [ ] Public text is strictly in English with no third-party competitor references
- [ ] Source files (`*.go`, `helpers/*.py`, `scripts/*.sh`) follow the code-only policy (no inline comments/docstrings)
- [ ] `NOTICE` and `THIRD_PARTY_LICENSES.md` updated if dependencies changed
