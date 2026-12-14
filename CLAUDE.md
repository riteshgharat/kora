@AGENTS.md

## Claude Code Directives (Kora v2.0)

- **Shared Skills & Scoping**: Canonical skills live in `.agents/skills/`. Global utility skills (`caveman*`, `ponytail*`, `find-skills`, `firecrawl`) live in `~/.agents/skills/`; `kora init` skips duplicating them locally and links only studio/persona skills.
- **20 Subagents & Commands**: Native wrappers live in `.claude/agents/<id>.md` and `.claude/commands/*.md` (`/kora`, `/ponytail-audit`, `/ponytail-review`, `/caveman`, `/roundtable-conference`, `/retro`).
- **Active Orchestration & Telemetry**:
  - Run governed workflows via `kora run "<prompt>" --harness claude-code --mode <mode>` or sync phases with `kora phase <1..7>`.
  - Inspect live traces with `kora logs --run latest` or `kora up --port 4173` (localhost `127.0.0.1` only).
- **Root Environment**: Configure `GEMINI_API_KEY`, `STITCH_API_KEY`, and optional MCP keys in `~/.kora/.env` (`kora env init` / `kora env check`).
- **Safety & Topologies**:
  - `parallel_read_only` (`Harsh`, `Susu`, `Hritik`, `Deven`) never hold write leases.
  - `single_writer_worktree` builders work in isolated `.kora/worktrees/` with SQLite OCC leases.
  - `clean_context_verifier` (`Raj`, `Shardy`, `Vicky`, `Sarth`) receive stripped context (`black_box_only: true` for `Sarth`).
- **Privacy & Audit**: Keep `docs/*.md` Role-Titles Only, keep `.kora/vdocs/AUDIT.md` git-ignored, and run `kora scrub` + `/ponytail-review` before merges.
