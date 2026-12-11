# Make duplicate match strategies composable with AND/OR rules

- STATUS: CLOSED
- PRIORITY: 60
- TAGS: duplicates, analyzer, ui, v1

Replace the single duplicate strategy with a composable rule engine.

Current limitation: DuplicateStrategy is one enum value (size-samples, full-hash, full-bytes, name, media-name, media-name-fuzzy), so users cannot combine criteria such as 'same size AND same name' or 'same hash OR fuzzy media title'.

Requirements:
- Model the matcher as an ordered list of rule groups. Clauses inside a group are AND-ed; groups are OR-ed (disjunctive normal form). A single group reproduces today's behavior.
- Every existing strategy becomes a clause type with its own parameters: size comparison, size plus first/last sample bytes, full SHA-256, full byte comparison, exact name, media title normalization, fuzzy media title.
- Preserve config compatibility: the existing duplicates.strategy value maps to one clause. Add a new TOML schema for rule groups and clauses; document it in docs/ANALYSIS.md and docs/CONFIGURATION.md.
- Evaluate cheap clauses first and compute hashes/byte comparisons lazily, once per file per run. Reuse results across groups.
- Add a rule editor in the Duplicates screen: add/remove clauses and groups, cycle clause type, edit numeric parameters, toggle AND/OR, preview the current rule, and start a scan with it. Keep the Settings screen able to show and save the persisted rule set.
- Keep cancellation, progress, filters, minimum size, and hard-link handling working.
- Tests: rule parsing and validation, AND/OR truth tables, equivalence with each legacy strategy, lazy hash reuse, and UI editor transitions.

Acceptance criteria:
- Users can build and run any combination of AND/OR clauses from the UI without editing TOML.
- Legacy configs produce the same groups as before.
- Invalid or empty rule sets show clear validation errors.
- Race-free, cancellable scans; documentation and CHANGELOG updated.

Related: Task(20261210-074212)
