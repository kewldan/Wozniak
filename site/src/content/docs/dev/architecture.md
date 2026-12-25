---
title: Architecture
description: Components, the path of an event and the reasons behind the main decisions.
---

```mermaid
flowchart TB
  subgraph machine["Machine with jobs"]
    timer["systemd timer, flock"] --> jobrun --> command
    agent["jobrun agent"]
  end
  subgraph compose["Docker Compose"]
    nginx -- "/api/" --> server["server (Go)"]
    nginx -- "/" --> web["web (Next.js)"]
    server --> db[("PostgreSQL + TimescaleDB")]
  end
  jobrun -- "POST /api/v1/events" --> nginx
  server -- "GET /healthz, /metrics" --> agent
  browser["Browser"] --> nginx
  server --> telegram["Telegram"]
```

| Component | Path | Stack |
|-----------|------|-------|
| Wrapper | `cmd/jobrun` | Go: `os/exec`, `net/http`, event types generated from the contract |
| Agent | `cmd/jobrun` (`jobrun agent`), `internal/hostmetrics` | Go: `net/http`, Prometheus text format |
| Server | `cmd/server`, `internal/` | Go: `net/http`, pgx, sqlc, goose |
| Database | `db/` | PostgreSQL + TimescaleDB |
| Panel | `web/` | Next.js, Tailwind CSS v4, shadcn/ui (Base UI), SWR |
| Proxy | `deploy/nginx` | nginx |

## The path of an event

```mermaid
sequenceDiagram
  participant T as systemd timer
  participant J as jobrun
  participant S as server
  participant D as database
  participant G as Telegram
  participant P as panel

  T->>J: start
  J->>S: start event
  S->>D: store the run
  S-->>J: 201
  J->>J: run the command
  J->>S: finish event, exit code 3
  S->>D: store the finish, compute the state, queue the alert
  S-->>J: 201
  J-->>T: exit code 3
  S->>G: "Ошибка выполнения задания"
  loop every 10 s
    P->>S: GET /api/v1/jobs
    S-->>P: state failed
  end
```

A missed start or finish has no event. A checker inside the server evaluates
all jobs every 15 s and queues alerts for the changes that only time causes.

## Server packages

| Package | Responsibility |
|---------|----------------|
| `monitor` | Pure rules: run status, job state, when to alert. No I/O |
| `store` | Queries, transactions, migrations. sqlc output plus hand-written wrappers |
| `api` | HTTP handlers, validation, problem responses |
| `apigen`, `agentapi` | Generated from `api/*.yaml` |
| `checker` | Periodic evaluation of every job |
| `hostcheck` | Polls the agents and tracks machine states |
| `notify` | Delivers the Telegram queue |
| `config` | Environment and `jobs.yaml` |

`cmd/server` only wires them together.

## Decisions

**The monitoring must not break the job.** `jobrun` always runs the command and
returns its exit code. Delivery has a time budget and never changes the result.

**States are computed, not stored.** They follow from the events, the settings
and the server clock, so a restart or a changed setting needs no repair. See
the [state model](/Wozniak/dev/state-model/).

**Only the server clock counts.** Clocks of the machines may be wrong, so
`occurred_at` is shown but never compared with a deadline.

**Events are pushed, machine health is pulled.** A run is short, and between
runs there is no process to ask. A machine lives all the time, and polling
tells a stopped agent from a machine that does not answer.

**Retries are safe.** The wrapper picks `run_id`, and the server keeps the first
event of each type for it.

**Alerts go through a queue in the database.** The transition and the message
are committed together with the event. A duplicate message is possible after an
attempt with an unknown outcome; a silent loss would be worse.

**One lock per job for transitions.** Event ingestion and the checker recompute
the state under the job's row lock, so they cannot announce the same change
twice.
