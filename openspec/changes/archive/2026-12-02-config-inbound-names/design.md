## Decision

Store overrides by config ID and stable inbound ID, copy them when cloning the base, and replace them in the config save transaction. Resolve both proxy declarations and routing references per subscription. The editor reads assignments from SQLite and keeps existing references when grants change.
