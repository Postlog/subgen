## Context

User connections and routing policies reference numeric inbound IDs. Existing stores can have the same inbound name on several nodes. The admin read endpoint exposes only non-secret Hysteria2 parameters.

## Decision

Use the stored inbound name directly for both the admin label and subscription proxy name. Enforce uniqueness with a SQLite unique index. Populate every existing inbound name with its former label (node name, hyphen, inbound name). Preserve case, spaces and country flags. SQLite checks the index in the same transaction. If two old labels were already identical, the migration rolls back.

Resolve omitted Hysteria2 passwords under the node update transaction's write lock. Reading them before the transaction could overwrite a concurrent rotation. Disabling obfuscation drops its password.

## Consequences

Existing subscriptions and external references retain their proxy names across the upgrade. Operators can subsequently rename an inbound independently of its node.
