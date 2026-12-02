## Context

User connections and routing policies reference numeric inbound IDs. Existing stores can have the same inbound name on several nodes. The admin read endpoint exposes only non-secret Hysteria2 parameters.

## Decision

Use the stored inbound name directly for both the admin label and subscription proxy name. Enforce uniqueness with a SQLite unique index. Keep the oldest row of each repeated name and append the inbound ID to later copies, adding trailing dashes if a candidate is occupied. This preserves existing IDs and permits startup with older stores. Rejecting legacy duplicates at startup would require offline repair.

Resolve omitted Hysteria2 passwords under the node update transaction's write lock. Reading them before the transaction could overwrite a concurrent rotation. Disabling obfuscation drops its password.

## Consequences

Clients see the new labels on subscription refresh. External configurations referencing the old proxy names need updating. Internally managed rules and user assignments continue to refer to the same IDs.
