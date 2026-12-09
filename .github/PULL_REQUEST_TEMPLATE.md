## Summary

<!-- Describe what this PR changes and why. -->

## Checklist

- [ ] All code, comments, logs, UI text, and docs are in English (no Cyrillic/non-English text)
- [ ] `CHANGELOG.md` updated with a concise entry
- [ ] Codegen up to date (`make generate`) if `openapi/` or any `contract.go` changed
- [ ] MCP parity checked (`internal/mcp/tools/*`, error classifiers, `apitest/mcp/`) if operator-facing functionality changed
- [ ] `make all` (`lint`, unit tests, SQLite integration tests, black-box `apitest`) passes locally
