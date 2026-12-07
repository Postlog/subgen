## Decision

Use the existing per-matcher catalog option at every depth. Preserve the flag through the existing recursive API and database fields and append it to the child matcher before wrapping it in parentheses. Logical containers continue to reject the flag. Keep the existing UDP guards for top-level rules to preserve their existing output.

Mihomo parses parameters on nested leaf matchers, including in v1.18.10 and v1.19.34. Emitting separate top-level rules could model a top-level OR, but would change the structure and would not cover AND or NOT.
