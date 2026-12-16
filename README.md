# SkillDeck

Local-first control plane for managing AI agent skills, prompts, agents, and context budgets across harnesses.

## Build

```sh
make web-build
make build
```

## Usage

```sh
./bin/skilldeck serve [--port 7420] [--host 127.0.0.1] [--open]
./bin/skilldeck status [--project <dir>]
./bin/skilldeck set <entity-name> --harness <id|all> --mode <auto|manual|off> [--project <dir>]
./bin/skilldeck profile list
./bin/skilldeck profile save <name> [--description <text>]
./bin/skilldeck profile apply <name>
./bin/skilldeck analyze
./bin/skilldeck doctor
./bin/skilldeck backup list
./bin/skilldeck backup restore <id>
```

## Commands

- `serve`: Starts the live watcher and local web UI/API server -> serves dashboard on `http://127.0.0.1:7420`.
- `status`: Prints per-harness visibility counts, startup token budget, and doctor totals -> tabular summary.
- `set`: Updates entity visibility policy and syncs harness configs -> updated policy rule count.
- `profile`: Lists, saves, or applies named visibility profiles -> profile list or applied snapshot.
- `analyze`: Runs Jev semantic graph and trigger collision analysis -> analysis summary and cost.
- `doctor`: Lists detected dependency, drift, and mount issues -> tabular diagnostics report.
- `backup`: Lists or restores doctor fix backups -> backup inventory or restored path.
