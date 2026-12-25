---
title: Database
description: Tables, aggregates, retention and rules for migrations.
---

```mermaid
erDiagram
  jobs ||--o{ runs : has
  runs ||--o| run_resources : "totals"
  runs ||--o{ run_samples : "measured by"
  runs ||--o{ events : "logged as"
  jobs ||--o| job_notification_state : "active problem"
  jobs ||--o{ telegram_outbox : "waiting alerts"
  hosts ||--o{ host_samples : "measured by"

  jobs {
    text id PK
    int start_interval_seconds
    int max_duration_seconds
    int start_grace_seconds
    int finish_grace_seconds
    timestamptz monitoring_since
    timestamptz removed_at
  }
  runs {
    uuid run_id PK
    text job_id FK
    timestamptz first_seen_at
    timestamptz start_received_at
    timestamptz finish_received_at
    smallint exit_code
    boolean late
  }
  run_resources {
    uuid run_id PK
    bigint cpu_time_ms
    bigint peak_rss_bytes
  }
  run_samples {
    timestamptz at
    uuid run_id
    double cpu_percent
    bigint rss_bytes
  }
  events {
    timestamptz received_at
    uuid run_id
    text type
    boolean duplicate
    jsonb payload
  }
  job_notification_state {
    text job_id PK
    text problem
    timestamptz problem_since
  }
  telegram_outbox {
    bigint id PK
    text job_id FK
    text status
    timestamptz ready_at
    timestamptz dispatch_started_at
  }
  hosts {
    text name PK
    text state
    timestamptz state_since
    timestamptz last_seen_at
  }
  host_samples {
    timestamptz at
    text host_name FK
    text metric
    double value
  }
```

`run_samples` and `events` have no foreign key to `runs`: they are hypertables
whose old chunks are dropped on their own schedule.

## What is kept and for how long

| Data | Kept |
|------|------|
| `jobs`, `runs`, `run_resources`, `hosts` | forever; removed jobs and machines are only marked |
| `events`, the raw log | 90 days |
| `run_samples`, `host_samples` | 30 days |
| `run_samples_hourly`, `host_samples_hourly`, `host_samples_daily` | 180 days |
| `run_samples_daily` | forever |

The aggregates are TimescaleDB continuous aggregates. Their refresh window
reaches 28 days back, inside the 30 days of raw samples, so an outage of that
length loses no totals.

Duplicates are recognised through `runs`, so dropping old events is safe.

## Queries

SQL lives in `db/queries` and becomes Go code with `make generate-db`. Do not
edit `internal/store/*.sql.go`.

## Migrations

The server applies `db/migrations` with goose at startup, over a connection
without the statement timeout.

- Files that are on `main` never change. Add a new one with the next number;
  CI compares the history with the base branch.
- Every migration has a `Down` part. `TestMigrationRoundTrip` goes up, down to
  zero and up again on TimescaleDB.
- Continuous aggregates cannot be created in a transaction. Such a file needs
  `-- +goose NO TRANSACTION` and `IF NOT EXISTS` or `if_not_exists` on every
  statement, because an interrupted run starts over from its first line.

The steps are in
[CONTRIBUTING.md](https://github.com/kewldan/Wozniak/blob/main/CONTRIBUTING.md#adding-a-database-migration).
