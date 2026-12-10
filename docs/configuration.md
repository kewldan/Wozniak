# Configuration

Secrets stay out of Git: `.env`, `config/jobs.yaml` and
`/etc/wozniak/jobrun.env` are ignored. Examples:
[`.env.example`](../.env.example),
[`config/jobs.example.yaml`](../config/jobs.example.yaml),
[`config/jobrun.env.example`](../config/jobrun.env.example).

## Server

| Variable | Default | Meaning |
|----------|---------|---------|
| `WOZNIAK_DATABASE_URL` | required | PostgreSQL URL |
| `WOZNIAK_TOKEN` | required | Sender token, at least 32 characters |
| `WOZNIAK_JOBS_FILE` | `/etc/wozniak/jobs.yaml` | Jobs file |
| `WOZNIAK_LISTEN_ADDR` | `:8080` | HTTP address |

The server does not start if a required variable is missing. Compose mounts
`config/` at `/etc/wozniak`. The Dev Container already sets dev values.

## Jobs

```yaml
jobs:
  - id: nightly-backup
    name: Nightly database backup
    start_interval: 24h
    max_duration: 30m
    start_grace: 10m
```

| Field | Required | Meaning |
|-------|----------|---------|
| `id` | yes | `[a-z0-9][a-z0-9_-]{0,62}`; also the systemd instance name |
| `name` | no | Panel name, defaults to `id` |
| `start_interval` | yes | Max time between run starts |
| `max_duration` | yes | Max time from start to finish |
| `start_grace` | no | Margin before "no expected start", default `1m` |

Durations are Go durations in whole seconds (`30s`, `5m`, `24h`). Unknown
fields, duplicate IDs and an empty list stop the server at startup.

The file is read at startup only; restart the server after editing it.

- New `id`: monitoring starts now (`monitoring_since`).
- Changed settings: apply from now; history stays.
- Removed `id`: hidden from the panel, history kept, events get
  `422 unknown_job`. If it comes back, monitoring starts over.

## Sender token

One token for all jobs: there is one machine and one team. Generate it with
`openssl rand -hex 32` and set the same value on the server (`.env`) and in
`/etc/wozniak/jobrun.env`. To rotate, change both and restart the server.

## jobrun

`/etc/wozniak/jobrun.env` (root, `0600`), loaded by
[`jobrun@.service`](../deploy/systemd/jobrun@.service):

| Variable | Meaning |
|----------|---------|
| `WOZNIAK_URL` | Server URL, for example `http://192.0.2.10:8080` |
| `WOZNIAK_TOKEN` | Sender token |

For a manual invocation, export both variables in the invoking shell or pass
them inline. The CLI reads the process environment and does not load dotenv
files. Missing or blank variables are reported by name in stderr. The command
still runs and its exit code is preserved. The systemd environment file is optional.

Delivery: each event is retried on network errors and HTTP 408, 429, 500,
502, 503 and 504 with backoff from 0.5 s doubling up to 5 s, for at most
10 s for the start and 1 minute for the finish, so a server or proxy
restart does not lose the finish. Other errors are printed once with the
problem `code` from the response. The command gets the same environment
without `WOZNIAK_TOKEN`. SIGINT, SIGTERM and SIGHUP are passed to the
command; jobrun waits for it and reports `128 + signal` as usual.

Use `jobrun <job-id> -- <command> [args...]`. The job ID follows the same
format as the jobs configuration above. `jobrun -h` and `jobrun --help` show
help. Invalid usage, including an invalid ID, missing separator or missing
command, returns exit code `2`.

## Demo jobs

[`examples/jobs`](../examples/jobs) holds one command per demo job in
[`config/jobs.example.yaml`](../config/jobs.example.yaml). Each file is named
after its job ID, so `jobrun@.service` finds it in `/usr/local/lib/wozniak/jobs`.

| Job | Command | Expected result |
|-----|---------|-----------------|
| `demo-success` | Works 3 s, exits `0` | `succeeded` |
| `demo-failure` | Prints an error to stderr, exits `3` | `failed`, exit code `3` |
| `demo-slow` | Sleeps 45 s with `max_duration: 30s` | `finish_overdue` after 30 s, then `succeeded` with `late: true` |

Run one by hand from the repository root:

```sh
jobrun demo-failure -- examples/jobs/demo-failure
```

`nightly-backup` has no command: it shows a job that never starts and turns
`start_overdue` once `start_interval` plus `start_grace` pass.
