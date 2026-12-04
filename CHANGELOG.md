# Changelog

subgen changes — one entry per PR, reverse-chronological. Non-trivial changes link to an
archived OpenSpec change in [`openspec/changes/archive/`](openspec/changes/archive/) (the former
ADR catalog was removed; older entries below still mention their ADR by number). The rule and
format are in [`AGENTS.md`](AGENTS.md) (section "Documenting changes"). There are no versions/tags:
the service is not released, deploy is continuous.

## 2026-12-04 — Index public reads and share admin panel observations (#136)

Preserve existing links and immediate mirror edits while removing catalog scans on warm reads. Coalesce panel observations across Users pages and prevent late polls from overwriting newer counters. [OpenSpec change](openspec/changes/archive/2026-12-04-optimize-read-paths/).

## 2026-12-04 — Select panel operations by installed 3x-ui version (#134)

Support mixed 3x-ui releases from 3.1.0 through 3.12.x in the server and CLI. Validate the installed panel version during node registration. Preserve confirmed grants on partial individual and bulk writes. [OpenSpec change](openspec/changes/archive/2026-12-04-panel-compatibility/).

## 2026-12-04 — Show and grant inbound access in the base profile ([4741423](https://github.com/Postlog/subgen/commit/4741423))
