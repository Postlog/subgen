-- 0022: authored rule-providers. A rule-provider gains a typed source ('external' for an
-- upstream URL, the legacy default; 'authored' for an operator-edited matcher list served
-- live by subgen as classical text). Authored matchers are stored recursively in
-- mihomo_authored_matchers (leaf matchers + logical AND/OR/NOT, no routing target; IP
-- matchers may carry no_resolve at any depth).

ALTER TABLE mihomo_rule_providers ADD COLUMN source TEXT NOT NULL DEFAULT 'external' CHECK (source IN ('external', 'authored'));

CREATE TABLE mihomo_authored_matchers (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    provider_id INTEGER NOT NULL REFERENCES mihomo_rule_providers(id) ON DELETE CASCADE,
    parent_id   INTEGER REFERENCES mihomo_authored_matchers(id) ON DELETE CASCADE,
    position    INTEGER NOT NULL,
    type        TEXT NOT NULL,
    value       TEXT,
    no_resolve  INTEGER NOT NULL DEFAULT 0 CHECK (no_resolve IN (0, 1))
);

CREATE INDEX idx_mihomo_authored_matchers_provider ON mihomo_authored_matchers(provider_id, parent_id, position);
CREATE INDEX idx_mihomo_authored_matchers_parent ON mihomo_authored_matchers(parent_id) WHERE parent_id IS NOT NULL;
