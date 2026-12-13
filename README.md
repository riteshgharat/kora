# `varena` — Ultra-Lightweight 18-Agent Virtual Office (< 25 MB RAM)

Single-binary Go CLI and local Excalidraw-aesthetic web command center for your **18-agent Autonomous Product Studio**, engineered to run smoothly alongside an IDE on a **4 GB RAM** machine (`< 10 MB` binary, `< 12 MB` Go server RAM, `< 18 MB` browser tab RAM, zero `node_modules`, zero Electron).

## Install & Build Instructions

Requires **Go 1.22+**.

```bash
# One-command install (adds varena to global PATH + runs `varena setup`)
# macOS / Linux / WSL:
./scripts/setup-varena.sh
# Windows PowerShell:
.\scripts\setup-varena.ps1
```

Or manually with Go:

```bash
# 1. Fetch fsnotify & gorilla/websocket
go mod tidy

# 2. Install `varena` globally onto your PATH (recommended: installs to $GOPATH/bin)
go install -ldflags="-s -w" .

# Or build a local binary in the current folder:
go build -ldflags="-s -w" -o varena .

# --- Cross-Compile Targets ---
# Linux (amd64 / arm64)
GOOS=linux   GOARCH=amd64 go build -ldflags="-s -w" -o dist/varena-linux-amd64 .
GOOS=linux   GOARCH=arm64 go build -ldflags="-s -w" -o dist/varena-linux-arm64 .

# macOS (Apple Silicon / Intel)
GOOS=darwin  GOARCH=arm64 go build -ldflags="-s -w" -o dist/varena-darwin-arm64 .
GOOS=darwin  GOARCH=amd64 go build -ldflags="-s -w" -o dist/varena-darwin-amd64 .

# Windows (amd64)
GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o dist/varena-windows-amd64.exe .
```

## CLI Commands

| Command | Description |
| :--- | :--- |
| `varena setup [--local] [--global]` | Installs skills & personas locally into `./.agents/` only (never creates `.claude/`, `.cursor/`, or `.gemini/`) or globally (interactively prompts for destination). |
| `varena init [--mode hackathon\|mvp\|bootstrap\|prod]` | Scaffolds `.varena/` (18 default agents, `PROJECT_STATE.json`, `events.jsonl`, `avatars/`, `recordings/`), public `docs/`, git-ignored `vdocs/`, `varena.manifest.json`, and updates `.gitignore`. |
| `varena hydrate` | Reads `varena.manifest.json` on a cloned repo and recreates missing `vdocs/*.md` and `.varena/` without touching `docs/*.md`. |
| `varena scrub` | Scans `docs/*.md` against `.varena/agents.config.json` and replaces any personal agent names with their mapped Role Titles before Git commits. |
| `varena add <path>` | Registers a parallel workspace path in `~/.varena/projects.json` (dormant projects use `0 MB` RAM). |
| `varena projects` | Lists all registered workspaces. |
| `varena emit --agent <name> --role <role> --status <active\|idle\|blocked> --tool <name> --tool-type <mcp\|plugin\|cli\|skill> --msg <text>` | Appends a timestamped NDJSON event to `.varena/events.jsonl` in `< 2ms` and broadcasts live over WebSocket. |
| `varena up [--port 4173] [--no-open]` | Starts the local HTTP/WebSocket server, watches `.varena/` and `vdocs/`, and opens the Virtual Agent Office UI. |

## Skill Setup (`varena setup`)

- **Local project setup (`varena setup --local`)**: Creates and populates `./.agents/` (`skills/` and `personas/`) along with `AGENTS.md`, `CLAUDE.md`, and `Rules.md` in the current directory **only** — it does not create `.claude/`, `.cursor/`, or `.gemini/` folders.
- **Global setup (`varena setup --global`)**: Prompts you to choose where to install skills globally (`~/.agents`, `~/.claude`, `~/.gemini/config`, `~/.cursor`, `~/.opencode`, or a custom path), and also installs `AGENTS.md`, `CLAUDE.md`, and `Rules.md`. Supports comma-separated selections or `--dest <path>`.
- **Interactive (`varena setup`)**: Prompts whether to run local or global setup.

## Quick Live Test

```bash
varena setup --local
varena init --mode hackathon
varena up --port 4173

# In a second terminal, watch agents light up on the canvas:
varena emit --agent "Prash" --role "Tech Lead / Architect" --status active --tool "Context7 MCP" --tool-type mcp --msg "Locking OpenAPI & SCHEMA.md contracts"
varena emit --agent "Isha" --role "Product Designer - UI/UX" --status blocked --tool "Figma MCP" --tool-type mcp --msg "Figma MCP disconnected"
varena scrub
```
