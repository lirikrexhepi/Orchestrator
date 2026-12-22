# Proposal: Layered Bot Memory

Status: Draft (design only; no backend storage changes yet)

## Current state

Today each bot gets:

- A single markdown file at `~/.orchestrator/bots/<bot-id>/memory.md` (`internal/bots/isolation.go`), budgeted with `DefaultMemoryBudgetBytes = 12288` (12 KB) and injected via `ReadBudgetedMemory` (`internal/bots/general_memory.go`), which drops `~~superseded~~` lines and expired `until YYYY-MM-DD` entries before truncating to `defaultBudgetedMemoryMaxChars` (3,000 chars).
- Key-value rows in SQLite (`bot_memory` / `BotMemoryEntry`) storing JSON values keyed by free-form slugs such as `dec19-queue-and-analytics`.
- Shared user profile context in `~/.orchestrator/bots/about_me.md` (`FormatGeneralMemoryForPrompt`), wrapped in `<about_user>` with instruction-injection filtering and a 2,000-char cap.

Problems observed in daily use:

- `memory.md` grows past its 12 KB budget (e.g. 32.2 KB) because bots append dated handoffs instead of updating durable facts.
- Opaque KV keys and raw JSON blobs surface poorly in the UI and hide whether a fact is current, stale, or superseded.
- Every run pays prompt weight for old history that is rarely relevant to the current task.
- There is no safe automatic condensation snapshot/rollback when a file shrinks.

## Proposed layout

Keep the shared `about_me.md` profile and SQLite bot metadata, and split per-bot memory into two clear layers under `~/.orchestrator/bots/<bot-id>/memory/`:

1. **Core file (`core.md`) — always loaded, capped at 2 KB**
   - Only durable identity, standing preferences, active constraints, and repository/workflow invariants.
   - Never contains chronological run logs or ticket dumps.
   - Injected on every run inside a small `<bot_core_memory>` data block.
   - Hard cap enforced on write (2,048 bytes); writes beyond the cap must condense or promote detail into a topic note.

2. **Topic notes (`notes/<slug>.md`) — opened on demand**
   - Focused, replace-in-place notes grouped by topic (for example: `release-process.md`, `falacy-board-rules.md`, `relay-destinations.md`).
   - Each note starts with compact metadata:
     ```markdown
     ---
     topic: Relay destinations
     updated: 2026-12-22
     source: run_01jf... (or owner)
     ---
     ```
   - Instead of loading full note bodies every turn, inject a **one-line index** (`memory/INDEX.md`, capped around 1.5 KB):
     ```markdown
     - relay-destinations — Default channels, aspect ratios, naming rules (2026-12-22, owner)
     - release-process — Tagging steps and CI checks before release (2026-12-20, run_01je...)
     ```
   - Bots open specific topic notes only when the task matches the index line.

## Update rules

- **Replace instead of append**: Updating a topic rewrites the current truth in that topic file and refreshes `updated` and `source`. Superseded claims are replaced rather than stacked under new dates.
- **Provenance on every note**: Every write records `source` (`owner`, `run:<id>`, or `routine:<id>`) and ISO date so the owner can see where a fact came from and trust or prune it quickly.
- **Keep prompt injection guardrails**: Reuse `LooksLikeInstruction` from `internal/bots/general_memory.go` on all bot-authored writes to `core.md`, `INDEX.md`, and `notes/*.md`.
- **Condensation with backup**: When `core.md` approaches 2 KB or a topic note exceeds ~4 KB, run a dedicated condensation pass that:
  1. Copies the previous file to `memory/.backups/<name>.<timestamp>.md` (keep last 5 per file).
  2. Rewrites the file in place, dropping resolved items while keeping standing rules and provenance dates.
  3. Surfaces a one-click restore entry in the UI if the owner wants the prior version back.

## Comparison with dusk.bot-style memory

| Dimension | Current Orchestrator | dusk.bot-style pattern | Proposed Orchestrator |
| --- | --- | --- | --- |
| Always-loaded memory | Single growing `memory.md` (truncated to 3 KB) | Tiny persistent identity/core persona | `core.md` capped at 2 KB |
| Detailed recall | Mixed into `memory.md` + opaque SQLite KV rows | Separate topic/memory files loaded when relevant | `notes/<slug>.md` opened on demand via one-line `INDEX.md` |
| Write style | Append-heavy dated handoffs | Curated fact updates | Replace-in-place with `source` + `updated` metadata |
| Bloat control | Hard char tail-slice at prompt time | Periodic consolidation | Soft/hard caps + condensation with timestamped backups |
| UI presentation | Raw markdown file + KB meter + KV slug list | Readable notes without storage plumbing | Plain notes view with readable titles, previews, and dates |

## Safe migration plan

No existing bot memory is deleted or overwritten silently:

1. **Lazy, non-destructive migration**: When a bot with legacy `memory.md` and/or `bot_memory` rows is migrated (explicit action first, automatic later behind a flag):
   - Snapshot original `memory.md` to `memory/.backups/legacy-memory.<timestamp>.md`.
   - Export legacy `bot_memory` SQLite rows to `memory/.backups/legacy-kv.<timestamp>.json`.
2. **Split & index**:
   - Extract standing rules and headings into `core.md` (trimmed under 2 KB).
   - Move remaining sections and KV entries into topic files under `notes/`, marking `source: legacy-migration` and original `updatedAt` dates.
   - Generate `INDEX.md` with one line per topic file.
3. **Dual-read rollout**:
   - During rollout, if `memory/core.md` does not exist yet, keep reading legacy `memory.md` via `ReadBudgetedMemory`.
   - Once migrated, keep the legacy files read-only inside `.backups/` so rollback is simply restoring the snapshot.
4. **UI compatibility**:
   - Keep `GetBotMemory` returning the editable core summary plus readable topic-note previews so the existing Memory tab works seamlessly before and after migration.
