# Wozniak — scheduled job run monitoring

Wozniak tells you whether periodic jobs (backups, data exports, reports) run
on time and succeed.

A small wrapper (`jobrun`) runs a command, reports its start and finish to a
central server, and keeps the command's exit code. The server stores the run
history and detects failures, missing finish confirmations and missed starts.
A web panel shows the current state of every job.

[Run it](#run-it-on-a-vm) ·
[States and deadlines](#states-and-deadlines) ·
[Event format](#event-format) ·
[Limits](#limits) ·
[Documentation](#documentation)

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
| Wrapper   | `cmd/jobrun` | Go: `os/exec` and `net/http`, event types generated from the API contract |
| Agent     | `cmd/jobrun` (`jobrun agent`), `internal/hostcheck`, `internal/hostmetrics` | Go: `net/http`, Prometheus text format |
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
internal/       server packages and types shared with jobrun
db/             SQL migrations and sqlc queries
docs/           design documents (configuration, state model)
web/            web panel
deploy/         nginx image, installer, systemd units
examples/       sample job commands
config/         example configuration (no secrets)
```

## Run it on a VM

These steps bring up the whole system on one clean Ubuntu 24.04 machine: the
server with the panel, and demo jobs started by systemd timers. On macOS,
install Docker as described in [CONTRIBUTING.md](CONTRIBUTING.md#1-install-docker),
do step 2 and run the demo commands by hand (end of step 4).

### 1. Install Docker

Follow [Linux (Ubuntu 24.04): Docker Engine](CONTRIBUTING.md#linux-ubuntu-2404-docker-engine)
(Docker Engine with the Compose plugin). Deadlines use server time, so check
that `timedatectl` shows `System clock synchronized: yes`.

### 2. Start the server and the panel

```sh
git clone https://github.com/kewldan/Wozniak.git
cd Wozniak
cp config/jobs.example.yaml config/jobs.yaml
(umask 077; cat > .env <<EOF
POSTGRES_USER=wozniak
POSTGRES_PASSWORD=$(openssl rand -hex 24)
POSTGRES_DB=wozniak
WOZNIAK_HTTP_PORT=8080
WOZNIAK_TOKEN=$(openssl rand -hex 32)
NEXT_PUBLIC_API_MODE=real
EOF
)
```

The example file has no machines to poll. To monitor the VM itself, follow
[the VM guide](docs/vm.md).

```sh
docker compose up -d --build
```

The first build takes a few minutes. Check the result:

```sh
curl -s http://localhost:8080/api/v1/health
```

The answer contains `"status":"ok"`. The panel at `http://<vm-address>:8080`
lists four jobs, all "Ожидает запуска" (`pending`).

### 3. Start the demo jobs on a schedule

```sh
sudo WOZNIAK_URL=http://localhost:8080 deploy/install.sh --env-file .env
```

The script takes the token from `.env`. Do not put a token on the `sudo`
command line or in its `--preserve-env` list: sudo writes the values to the
system log. If you installed that way before, see
[rotating the tokens](docs/vm.md#rotate-tokens).

The script builds `jobrun` (with Go if it is installed, which must be 1.27 or
newer, otherwise in a Docker container), installs it with the demo commands
and systemd units, and enables a timer for each demo job. The timers fire every five
minutes. To run jobs on another machine, clone the repository there, put
`WOZNIAK_TOKEN=…` in a file with mode `0600`, and pass that file and the
address of the server as `WOZNIAK_URL`.

### 4. Try the demo commands

| Job | What it does | What the panel shows |
|-----|--------------|----------------------|
| `demo-success` | Works 3 s, exits `0` | `succeeded` |
| `demo-failure` | Prints an error, exits `3` | `failed`, exit code `3` |
| `demo-slow` | Sleeps 45 s with a 30 s limit | `finish_overdue` after 30 s, then `succeeded`, marked late |
| `nightly-backup` | Has no command | `pending`, then `start_overdue` after 24 h 10 min |

Run one now instead of waiting for its timer, and read its output:

```sh
sudo systemctl start jobrun@demo-success.service
journalctl -u jobrun@demo-success.service -n 20
```

See a missed start: stop a timer, and about 6 minutes after the last run the
job turns `start_overdue`.

```sh
sudo systemctl stop jobrun@demo-success.timer
```

Without systemd, build `jobrun` with `make build` (Go 1.27 or newer) and
run a command by hand:

```sh
export WOZNIAK_URL=http://localhost:8080
export WOZNIAK_TOKEN="$(sed -n 's/^WOZNIAK_TOKEN=//p' .env)"
bin/jobrun demo-failure -- examples/jobs/demo-failure
```

### 5. Add your own job

Describe the job in `config/jobs.yaml`. The example file already has this one:

```yaml
jobs:
  - id: nightly-backup
    name: Nightly database backup
    start_interval: 24h
    max_duration: 30m
    start_grace: 10m
```

The server reads the file at startup, so restart it after every edit:

```sh
docker compose restart server
```

Create a directory with demo data to back up, then put the command in a file
named after the job ID:

```sh
sudo install -d -m 0700 /var/lib/wozniak-demo /var/lib/wozniak-demo/data
printf 'Wozniak backup example\n' | sudo tee /var/lib/wozniak-demo/data/example.txt

sudo tee /usr/local/lib/wozniak/jobs/nightly-backup <<'EOF'
#!/bin/sh
set -eu
exec tar -czf /var/lib/wozniak-demo/nightly-backup.tar.gz -C /var/lib/wozniak-demo data
EOF
sudo chmod 0755 /usr/local/lib/wozniak/jobs/nightly-backup
```

Give its timer a schedule that matches `start_interval` and turn it on. Step 3
has already installed the `jobrun@.service` and `jobrun@.timer` templates:

```sh
sudo mkdir -p /etc/systemd/system/jobrun@nightly-backup.timer.d
sudo tee /etc/systemd/system/jobrun@nightly-backup.timer.d/schedule.conf <<'EOF'
[Timer]
OnCalendar=
OnCalendar=*-*-* 03:00:00
EOF
sudo systemctl daemon-reload
sudo systemctl enable --now jobrun@nightly-backup.timer
```

All settings are in [docs/configuration.md](docs/configuration.md). HTTPS,
updates and the team's own stand are in [docs/vm.md](docs/vm.md).

## States and deadlines

The server derives two deadlines from the job settings:

- **Finish:** start of the run + `max_duration` + `finish_grace`.
  The optional `finish_grace` adds time before a run is overdue.
  It is zero by default and on versions without this setting.
- **Next start:** last activity + `start_interval` + `start_grace`. Before the
  first run, the count starts when the server first sees the job.

| State | In the panel | Meaning |
|-------|--------------|---------|
| `pending` | Ожидает запуска | No runs since monitoring started and the next start is not due |
| `running` | Выполняется | The latest run started and its finish is not due |
| `succeeded` | Успешно | The latest run finished with exit code `0` |
| `failed` | Ошибка | The latest run finished with another exit code |
| `finish_overdue` | Нет подтверждения завершения в срок | The latest run started, but no finish came in time |
| `start_overdue` | Нет ожидаемого запуска | The next run did not start in time |

- Deadlines use the time the server received an event, never the clock of the
  machine that runs the job.
- `finish_overdue` means that no confirmation came. The command may have hung,
  died with its machine, or finished while the server was unreachable.
- A finish that comes late still counts: the run becomes `succeeded` or
  `failed` and is marked late.
- If both deadlines have passed, `finish_overdue` wins: a hung run holds the
  lock and blocks the next starts.
- A run within its limit is never a missed start, even if it lasts longer than
  the interval.
- States are computed from the database, so a server restart changes nothing.
- The run history of a job can be filtered by status and by lateness and sorted
  from the newest or the oldest run. In the API these are the `status`, `late`
  and `order` parameters of `GET /api/v1/jobs/{job_id}/runs`, see
  [api/README.md](api/README.md#read-api-for-the-panel).

The exact rules and worked examples are in
[docs/state-model.md](docs/state-model.md).

## Event format

`jobrun` sends two events per run to `POST /api/v1/events` with the header
`Authorization: Bearer <token>`. Both carry the same `run_id`.

```json
{
  "type": "start",
  "job_id": "nightly-backup",
  "run_id": "019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61",
  "occurred_at": "2026-11-20T03:00:00.412Z",
  "host": "vm-01"
}
```

```json
{
  "type": "finish",
  "job_id": "nightly-backup",
  "run_id": "019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61",
  "occurred_at": "2026-11-20T03:00:05.020Z",
  "host": "vm-01",
  "exit_code": 2,
  "duration_ms": 4608,
  "message": "command exited with code 2"
}
```

| Field | Event | Meaning |
|-------|-------|---------|
| `type` | both | `start` or `finish` |
| `job_id` | both | Job ID from `config/jobs.yaml` |
| `run_id` | both | UUID of the run, generated by `jobrun` |
| `occurred_at` | both | Clock of the job's machine, for display only |
| `host` | both, optional | Name of the job's machine |
| `exit_code` | finish | `0`–`255`; `128 + N` after signal `N` |
| `duration_ms` | finish | Run time measured by `jobrun` |
| `message` | both, optional | Short note, up to 1024 characters |
| `resources` | finish, optional | CPU time and memory, Linux only |

The server answers `201` to a new event and `200` with `"duplicate": true` to
a repeated one, so a retry never creates a second run. A finish without a
start is accepted too. Error codes and more examples are in
[api/README.md](api/README.md); the full contract is
[api/openapi.yaml](api/openapi.yaml).

## Jobrun event delivery

Set `WOZNIAK_URL` and `WOZNIAK_TOKEN` to report a `start` before the command
and a `finish` after it completes. Without either value, jobrun warns on
stderr and runs the command without reporting.

Each event is retried until its delivery budget runs out: 10 seconds for the
start and one minute for the finish by default. One attempt takes at most five
seconds. Jobrun retries network errors and HTTP 408, 429, 500, 502, 503, and 504. Retries send the same event, so the server
can recognize duplicates. See [jobrun configuration](docs/configuration.md#jobrun)
for budgets, backoff, and environment overrides.

The start attempts run before the command and finish attempts run after it.
If delivery fails, jobrun logs the error to stderr (journald under systemd).
The command still runs and jobrun returns the command's exit code.

Jobrun passes SIGINT, SIGTERM, SIGHUP and SIGQUIT to the command. What a signal
does depends on the moment:

| Signal arrives | Command | Exit code | Finish event |
|----------------|---------|-----------|--------------|
| while the start is being sent | not started | `128 + signal` | sent within 5 s, with a note |
| while the command runs | gets the signal | as the command ends | sent as usual |
| while the finish is being sent | already done | the command's own | tried once more at once, up to 5 s |

Ctrl+C and Ctrl+\ in a terminal reach the command directly, so jobrun does not
repeat them. To stop such a foreground job from another terminal, send SIGTERM
to jobrun rather than SIGINT. A signal ignored at the start, as under
`nohup`, stays ignored.

## Limits

- **Monitoring only.** Wozniak does not start, stop or restart jobs. systemd
  (or cron) does that, and the panel is read-only.
- **No access control in the panel.** Anyone who can open the address can read
  job names, history and messages. Only sending events needs a token.
- **No HTTPS of its own.** Events carry the token, so outside a trusted
  network put the server behind a proxy with TLS.
- **One token for all jobs.** Any machine that has it can report any job.
- **Jobs are set in a file.** There is no editor in the panel, and an edit
  needs a server restart.
- **Intervals, not calendars.** "Weekdays only" cannot be expressed: pick a
  `start_interval` that covers the longest gap.
- **Undelivered events are lost.** `jobrun` retries within its time budget
  and keeps no queue on disk. If the server is down longer than that, the run
  shows no start or no finish confirmation.
- **A skipped start is silent.** When the previous run still holds the lock,
  the new one exits with code `1` and sends nothing.
- **A killed wrapper is silent.** SIGKILL, for example from the OOM killer,
  ends jobrun without a finish event, and outside systemd the command may keep
  running.
- **Demo jobs run as root.** So does any job without a `User=` setting, see
  [Run a job as another user](docs/vm.md#run-a-job-as-another-user).
- **Reaction time.** The server checks deadlines on every request, and the
  panel refreshes every 10 s, so a change shows up within about 10 s.
- **CPU and memory are approximate.** They are measured on Linux only, every
  5 s, for the command itself and not for its whole process tree. For a command
  shorter than 5 s, peak memory is never shown below jobrun's own. Samples are
  kept for 30 days, hourly totals for 180. The raw event log is kept for 90 days, run history
  is never deleted.
- **One server, one database.** There is no replication, and backups of the
  database are up to you.

## Development

The development environment runs in a Dev Container (Docker + VS Code).
[CONTRIBUTING.md](CONTRIBUTING.md) walks through the setup on macOS, Windows
and Linux, and describes the branch, commit and pull request workflow.

- `main` is protected: changes land only through pull requests with green CI.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/).

Interactive API reference: <https://wozniak.m3105.ru/api/docs>
(the raw contract is served by the server at `/api/openapi.yaml`).

## Documentation

| Document | What is inside |
|----------|----------------|
| [docs/configuration.md](docs/configuration.md) | Every setting of the server, jobs and `jobrun` |
| [docs/state-model.md](docs/state-model.md) | Exact rules for states and deadlines |
| [docs/vm.md](docs/vm.md) | Team stand, HTTPS through Traefik, updates, timers |
| [docs/testing.md](docs/testing.md) | Unit tests and the end-to-end scenario |
| [api/README.md](api/README.md) | HTTP API with examples |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Development environment and workflow |

## Team

| Name          | GitHub nickname | Responsibility scope |
| ------------- | --------------- | -------------------- |
| Fedor Fomenko | MrFome14        | Frontend development      |
| Petr Khrapov | k7ndcat        | Backend development     |
| Maria Shushpanova | Kalaymaga | Backend development |
