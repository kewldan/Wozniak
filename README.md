# Wozniak — scheduled job run monitoring

Wozniak tells you whether periodic jobs (backups, data exports, reports) run
on time and succeed.

A small wrapper (`jobrun`) runs a command, reports its start and finish to a
central server, and keeps the command's exit code. The server stores the run
history and detects failures, missing finish confirmations and missed starts.
A web panel shows the current state of every job.

> Work in progress. Sections below are filled in as the project grows.

## Architecture

```
 Ubuntu VM                                    Docker Compose
┌──────────────────────────┐                ┌──────────────────────────────────┐
│ systemd timer            │                │ nginx ──/api──▶ server (Go)       │
│   └─ flock jobrun ──────────HTTP + token──▶│   │               │               │
│        └─ command        │   start/finish │   └──/──▶ web     ▼               │
└──────────────────────────┘                │       (Next.js)  PostgreSQL       │
                                            │                  + TimescaleDB    │
                                            └──────────────────────────────────┘
```

| Component | Path | Stack |
|-----------|------|-------|
| Wrapper   | `cmd/jobrun` | Go, standard library |
| Agent     | `cmd/jobrun` (`jobrun agent`), `internal/hostcheck` | Go, standard library |
| Server    | `cmd/server`, `internal/` | Go, `net/http`, pgx, sqlc, goose |
| Database  | `db/` | PostgreSQL + TimescaleDB |
| Web panel | `web/` | Next.js, Tailwind CSS v4, shadcn/ui (Base UI), SWR |
| Proxy     | `deploy/nginx` | nginx |

Run events are pushed: `jobrun` sends `start` and `finish` to the server.
Machine health is pulled: the server polls `jobrun agent` on every machine
from the `hosts` list every 15 s and shows each machine as online, agent
down or unreachable. See [push and pull](api/README.md#push-and-pull).

## Repository layout

```
api/            HTTP API contract (OpenAPI) and request examples
cmd/            entry points (server, jobrun)
internal/       server and wrapper packages
db/             SQL migrations and sqlc queries
docs/           design documents (configuration, state model)
web/            web panel
deploy/         nginx config, systemd units
examples/       sample job commands
config/         example configuration (no secrets)
```

## Development

The development environment runs in a Dev Container (Docker + VS Code).
[CONTRIBUTING.md](CONTRIBUTING.md) walks through the setup on macOS, Windows
and Linux, and describes the branch, commit and pull request workflow.

- `main` is protected: changes land only through pull requests with green CI.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/).

Interactive API reference: <https://wozniak.m3105.ru/api/docs>
(the raw contract is served by the server at `/api/openapi.yaml`).

## Jobrun event delivery

Set `WOZNIAK_URL` and `WOZNIAK_TOKEN` to report a `start` before the command
and a `finish` after it completes. Without either value, jobrun warns on
stderr and runs the command without reporting.

Each event gets up to ten HTTP attempts within its delivery budget, with a
five-second timeout per attempt. Jobrun retries network errors and HTTP
408, 429, 500, 502, 503, and 504. Retries send the same event, so the server
can recognize duplicates. See [jobrun configuration](docs/configuration.md#jobrun)
for budgets, backoff, and environment overrides.

The start attempts run before the command and finish attempts run after it.
If delivery fails, jobrun logs the error to stderr (journald under systemd).
The command still runs and jobrun returns the command's exit code.

## Team

| Name          | GitHub nickname | Responsibility scope |
| ------------- | --------------- | -------------------- |
| Fedor Fomenko | MrFome14        | Frontend development      |
| Petr Khrapov | k7ndcat        | Backend development     |
| Maria Shushpanova | Kalaymaga | Backend development |
