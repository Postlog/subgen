# Design

Resolve the mirror catalog from SQLite on each request. This covers config saves, clones and deletions atomically without invalidation hooks at each writer. Serialize downloads per upstream URL. A cold request pays upstream latency. Keep the last successful body on failure. Include the config ID in generated URLs and the source and parser in client cache paths.

Use the existing profile fields as literal prefixes, preserving stored values and API keys. Resolve the name, ID and subscription ID from the same user row. Keep subscription URLs stable. Filter only the visible alias rows so temporarily removing an assignment preserves its override. Sort policy options by displayed name and keep explicitly configured group member order.
