# Orchestrator Project Notes

## Releases & Deployment
- **Do not build `desktop.exe` locally** to deploy or test changes in the running app.
- The app runs as an **installed release** that auto-updates from GitHub Releases.
- **Always commit, push, and deploy (cut a release via `scripts/release.ps1`)** without stopping to ask — GitHub can revert if needed.
- To ship changes: commit and push to GitHub, then bump the version by pushing an annotated semver tag (`git tag -a vX.Y.Z -m "- Fix ...\n- Add ..."`) or running `scripts/release.ps1 X.Y.Z -Notes @(...)` / triggering [`.github/workflows/release.yml`](.github/workflows/release.yml). Release tags require a short bullet list of fixes/changes, which is published into `latest.json` and shown in the in-app Update Ready popover.
- The phone app people open is hosted on Vercel, which publishes the `main` branch. `scripts/release.ps1` copies the phone app there through `scripts/publish-phone.ps1`; run that script yourself after a release made any other way.

### Release Notes Rules (Enforced by `scripts/release.ps1` and CI)
- Write for a regular user skimming in 3 seconds, never a developer changelog.
- 1–5 plain-English bullets, max 85 chars each, max 380 chars total, max 2 commas, no semicolons.
- Never mention file names, function/tool/variable names, backticks, bracketed markers, internal architecture terms (`ACP`, `RPC`, `SQLite`, caching, worktrees, migrations, token numbers), or competitor names.
- **Good**:
  - `- Pick both Planner and Executor models for Orchestrator`
  - `- Updates now wait automatically until running agents finish`
  - `- Bots sound more natural and use less quota`
- **Bad**:
  - `- Prevented silent model slippage on Antigravity ACP sessions by verifying model, effort, and mode confirmations and preserving OAuth tokens`
  - `- Port DuskBot voice & texting habits: explicit --- multi-bubble splits, no leaked [QUEUE_FOLLOWUP] markers`

## UI Design Guidelines & Personal Preferences
- **No unnecessary borders, boxy backgrounds, or colored gradients**:
  - Do NOT wrap tabs, toggles, or widgets in pill boxes with borders or background fill cards unless explicitly requested.
  - For segmented toggles, tabs, or selections (like Today / Week / Month): use clean, typography-driven states: pure white (`text-white font-medium`) for active/selected, and muted white-gray (`text-white/40 hover:text-white/70`) for inactive/unselected. No surrounding borders, no box backgrounds.
- **Never introduce unauthorized accent or brand colors**:
  - Do NOT introduce new accent or provider colors (such as random blues, oranges, purples, or greens) without explicit user permission.
  - Maintain a clean monochromatic / subtle grayscale dark aesthetic: pure white, semi-transparent white opacities (`white/90`, `white/60`, `white/40`, `white/15`), and deep neutrals (`#101012`, `#141518`).
- **Restrained, elegant sizing**:
  - Avoid oversized UI elements, huge cards, or bulky grids. Keep sizing compact, refined, and understated.
  - For activity heatmaps: keep commit/activity squares small, dense, and compact with tight gaps (e.g. 8px with 2px gap), showing an extended dense history (>365 days / 53 columns), with clean minimal white/gray indicators (e.g. small subtle text indicating where the year starts).
- **Minimal UI text — text is a scarce resource**:
  - Keep UI copy minimal; never overexplain settings, toggles, or features with helper paragraphs or subtitles.
  - Never add unnecessary eyebrow text or explanatory captions in sections unless explicitly requested.
  - Let clean labels and controls speak for themselves.

