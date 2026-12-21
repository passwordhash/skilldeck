# SkillDeck

Local-first control plane for discovering, inspecting, and syncing AI coding agent skills, prompts, agents, and startup context budgets across multiple harnesses.

## Features

- **Multi-Harness Sync**: Built-in adapters for **Pi**, **Codex**, and **Antigravity**, plus custom directory adapters via `~/.config/skilldeck/harnesses`.
- **Visibility Policies & Profiles**: Control per-entity visibility (`auto`, `manual`, `off`) globally or per project, and switch setups via named presets.
- **Embedded Web Workbench**: Single binary serving a live-reloading dashboard (`Graph`, `Matrix`, `Context & Sessions`, and `Doctor`) backed by a filesystem watcher.
- **Safe Diagnostics & Backups**: Detect broken symlinks, split-brain mounts, missing dependencies, and config drift with reversible fixes and pre-restore backups.
- **Semantic Analysis (Optional)**: Opt-in Jev LLM analysis for implicit dependency edges and trigger collisions.

## Quick Start

### Prerequisites

- Go `1.26+`
- Node.js `20+` and `npm`

### Build & Run

Build the embedded frontend first, then compile the single Go binary:

```sh
make web-build
make build
./bin/skilldeck serve --open
```

The dashboard starts at `http://127.0.0.1:7420` by default (running `./bin/skilldeck` with no arguments also starts `serve`).

Cross-platform static builds:

```sh
make build-darwin-arm64
make build-linux-amd64
```

## CLI Usage

```sh
./bin/skilldeck serve [--port 7420] [--host 127.0.0.1] [--open]
./bin/skilldeck status [--project <dir>]
./bin/skilldeck set <entity-name-or-id> --harness <id|all> --mode <auto|manual|off> [--project <dir>]
./bin/skilldeck profile list
./bin/skilldeck profile save <name> [--description <text>]
./bin/skilldeck profile apply <name-or-id>
./bin/skilldeck analyze
./bin/skilldeck doctor
./bin/skilldeck backup list
./bin/skilldeck backup restore <id>
```

### Commands

- `serve` — runs startup scan, syncs stored policies, starts filesystem watcher, and serves the web UI and REST API.
- `status` — prints per-harness visibility counts (`auto` / `manual` / `off`), startup token budgets, and Doctor summary.
- `set` — updates global or project-scoped visibility policy for an entity and syncs harness configs.
- `profile` — lists, saves, or applies named visibility profiles.
- `analyze` — runs Jev semantic graph and trigger collision analysis (requires configured provider key).
- `doctor` — scans and reports dependency, drift, and mount issues.
- `backup` — lists or restores backups created before Doctor fixes (creating a pre-restore backup automatically).

## Storage & Environment

- `SKILLDECK_HOME` — overrides the base home directory (useful for isolated sandboxes and testing; defaults to `$HOME`).
- `~/.local/share/skilldeck/` — SQLite catalog & policy database (`state.db`), projections, and file backups.
- `~/.config/skilldeck/` — runtime configuration (`config.json`) and custom harness definitions (`harnesses/`).

## Development Checks

```sh
make test
make lint
npm --prefix web run lint
npm --prefix web run type-check
```
