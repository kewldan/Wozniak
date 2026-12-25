---
title: Configuration
description: Every setting of the server, jobs, machines, jobrun and the agent.
---

Secrets stay out of Git: `.env` and `config/jobs.yaml` are ignored, and
`/etc/wozniak/jobrun.env` lives outside the repository. Examples:
[`.env.example`](https://github.com/kewldan/Wozniak/blob/main/.env.example),
[`config/jobs.example.yaml`](https://github.com/kewldan/Wozniak/blob/main/config/jobs.example.yaml),
[`config/jobrun.env.example`](https://github.com/kewldan/Wozniak/blob/main/config/jobrun.env.example).

## Server

| Variable | Default | Meaning |
|----------|---------|---------|
| `WOZNIAK_DATABASE_URL` | required | PostgreSQL URL |
| `WOZNIAK_TOKEN` | required | Sender token, at least 32 characters |
| `WOZNIAK_JOBS_FILE` | `/etc/wozniak/jobs.yaml` | Jobs file |
| `WOZNIAK_LISTEN_ADDR` | `:8080` | HTTP address |
| `WOZNIAK_AGENT_TOKEN` | required with `hosts` | Agent token, at least 32 characters |
| `WOZNIAK_TELEGRAM_BOT_TOKEN` and `WOZNIAK_TELEGRAM_CHAT_ID` | unset | Enable Telegram alerts when both are set |
| `WOZNIAK_AGENT_POLL_INTERVAL` | `15s` | How often the server polls every agent, `1s` to `10m` |

The server does not start if a required variable is missing or invalid. A token
must not contain spaces or control characters, and example values that start
with `change-me` are rejected. Compose mounts
`config/` at `/etc/wozniak`. The Dev Container already sets dev values.

The server uses up to 10 database connections and cancels statements after
10 s. Set `pool_max_conns` or `statement_timeout` in `WOZNIAK_DATABASE_URL` to
change this. The API also limits its own requests: 4 s for an event, 10 s for a
read. Migrations run without the statement limit.

## Jobs

```yaml
defaults:
  start_grace: 2m
  finish_grace: 1m

jobs:
  - id: nightly-backup
    name: Nightly database backup
    start_interval: 24h
    max_duration: 30m
    start_grace: 10m
    finish_grace: 5m
```

| Field | Required | Meaning |
|-------|----------|---------|
| `id` | yes | `[a-z0-9][a-z0-9_-]{0,62}`; also the systemd instance name |
| `name` | no | Panel name, defaults to `id` |
| `start_interval` | yes | Max time between run starts |
| `max_duration` | yes | Expected time from start to finish |
| `start_grace` | no | Margin before "no expected start", default `1m` |
| `finish_grace` | no | Margin after `max_duration` before "no finish in time" and the late mark, default `0s` |

`defaults` is optional and sets `start_grace` and `finish_grace` for every
job that does not set its own value. A job value always wins, `0s` included.
Rules for deadlines: [state model](/Wozniak/dev/state-model/).

Durations are Go durations in whole seconds (`30s`, `5m`, `24h`). Unknown
fields (in a job or in `defaults`), negative margins, duplicate IDs and an
empty list stop the server at startup. So does a second YAML document: keep
`jobs` and `hosts` in one, without `---` between them.

The file is read at startup only; restart the server after editing it.

- New `id`: monitoring starts now (`monitoring_since`).
- Changed settings: apply from now; history stays.
- Removed `id`: hidden from the panel, history kept, events get
  `422 unknown_job`. If it comes back, monitoring starts over.

## Machines

The same file lists the machines whose agents the server polls:

```yaml
hosts:
  - name: m3105
    address: host.docker.internal:9105
```

| Field | Required | Meaning |
|-------|----------|---------|
| `name` | yes | Hostname, the value jobrun sends in the `host` field of events |
| `address` | yes | `host:port` of `jobrun agent` on that machine (FQDN or IP) |

The section is optional. With machines listed, the server needs
`WOZNIAK_AGENT_TOKEN`. The server requests `GET /healthz` first and then `GET /metrics` within the same poll timeout. A
machine changes state after two failed polls in a row:

| State | Meaning |
|-------|---------|
| `unknown` | Listed, no result yet |
| `online` | The agent answered |
| `agent_down` | The machine answered, the agent did not: connection refused, HTTP error, invalid answer or wrong token |
| `unreachable` | No answer from the machine: timeout, DNS or network error |

`state_since` of a failed state is the time of the first failed poll. Once
down, a machine switches between `agent_down` and `unreachable` only after two
polls in a row of the other kind, and `state_since` is then the first of them.
If the agent reports another hostname, the server logs a warning. Every
change is logged as `host <name>: <from> -> <to> since <time> (<reason>)`.
Removed and returning machines behave like jobs. The panel and
`GET /api/v1/hosts` never show the address.

In Compose the server reaches the host it runs on as `host.docker.internal`
(`host-gateway`, the `docker0` address, usually `172.17.0.1`), so the agent
on that host must listen there, not on `127.0.0.1`.

## Sender token

One token for all jobs: there is one machine and one team. Generate it with
`openssl rand -hex 32` and set the same value on the server (`.env`) and in
`/etc/wozniak/jobrun.env`. To rotate, change both and restart the server.

## Agent token

A second token, `WOZNIAK_AGENT_TOKEN`, goes the other way: the server sends
it to the agents. Set the same value in `.env` and in
`/etc/wozniak/jobrun.env` on every machine. A machine therefore holds only a
token that lets someone read the agent's hostname, version and uptime and the
machine's load, memory and disk usage, and the sender token that lets it report
runs; neither runs anything on it.

## jobrun

`/etc/wozniak/jobrun.env` (root, `0600`), loaded by
[`jobrun@.service`](https://github.com/kewldan/Wozniak/blob/main/deploy/systemd/jobrun@.service). `deploy/install.sh`
writes it. A rerun changes only the variables that are given a value and keeps
all other lines and comments. Pass tokens in a file, because sudo logs the
variables on its command line:

```sh
sudo deploy/install.sh --env-file FILE
```

The script takes the names below from that file and from the environment, which
wins:

| Variable | Default | Meaning |
|----------|---------|---------|
| `WOZNIAK_URL` | unset | Server URL, for example `http://192.0.2.10:8080` |
| `WOZNIAK_TOKEN` | unset | Sender token |
| `WOZNIAK_AGENT_TOKEN` | unset | Agent token; `jobrun agent` refuses to start without it |
| `WOZNIAK_AGENT_LISTEN` | `127.0.0.1:9105` | Agent address |
| `WOZNIAK_AGENT_DISKS` | unset | Comma-separated absolute paths for additional filesystems, up to 16 including `/` |
| `WOZNIAK_START_BUDGET` | `10s` | Total time to deliver start, up to `1m` |
| `WOZNIAK_FINISH_BUDGET` | `1m` | Total time to deliver finish, up to `10m` |
| `WOZNIAK_RETRY_BACKOFF` | `500ms` | First base retry pause, up to `10m` |
| `WOZNIAK_RETRY_MAX_BACKOFF` | `5s` | Maximum base retry pause before jitter, up to `10m` |

For a manual invocation, export both variables in the invoking shell or pass
them inline. The CLI reads the process environment and does not load dotenv
files. Missing or blank variables are reported by name in stderr. The command
still runs and its exit code is preserved. The systemd environment file is optional.

Use positive Go durations (for example `250ms`, `15s`, or `2m`).
Unset values use defaults. Invalid or out-of-range values warn on stderr
and use defaults. If the initial backoff exceeds the maximum, both
backoffs use their defaults and jobrun prints a warning.

Jobrun retries an event until its delivery budget runs out: after network
errors and HTTP 408, 429, 500, 502, 503, and 504. The base pause doubles up to the configured
maximum. Each actual pause is randomly adjusted by up to 20% in either
direction. A delivery budget includes requests and retry pauses. An
individual request has a 5-second timeout and can end sooner if the
delivery budget expires. Other HTTP errors are printed once with the
problem `code` from the response when available.

Keep both delivery budgets below the job's `start_interval`. Plan for the
sum of the start budget, command runtime, and finish budget to fit in that
interval. The systemd unit holds the `flock` lock until jobrun exits, so an
overlapping scheduled run is skipped.

The command gets the same environment without `WOZNIAK_TOKEN` and
`WOZNIAK_AGENT_TOKEN`. Jobrun passes SIGINT, SIGTERM, SIGHUP and SIGQUIT to it.
What a signal does depends on the moment:

| Signal arrives | Command | Exit code | Finish event |
|----------------|---------|-----------|--------------|
| while the start is being sent | not started | `128 + signal` | sent within 5 s, with a note |
| while the command runs | gets the signal | as the command ends | sent as usual |
| while the finish is being sent | already done | the command's own | tried once more at once, up to 5 s |

Ctrl+C and Ctrl+\ in a terminal reach the command directly, so jobrun does not
repeat them. To stop such a foreground job from another terminal, send SIGTERM
to jobrun rather than SIGINT. A signal ignored at the start, as under `nohup`,
stays ignored.

Use `jobrun <job-id> -- <command> [args...]`. The job ID follows the same
format as the jobs configuration above. `jobrun -h` and `jobrun --help` show
help. Invalid usage, including an invalid ID, missing separator or missing
command, returns exit code `2`.

### Process resources

On Linux, jobrun samples the direct command's `/proc/<pid>/stat` (user +
system CPU ticks) and `status` (VmRSS, VmHWM) every 5 seconds. Use `exec` in a
shell script to sample the program that replaces the shell. These points
do not represent an entire process tree.

The first 200 valid points go into `finish.resources.samples`. Totals keep
updating after that. Linux wait statistics supply the final CPU time, which
can include children reaped by the command.

Peak memory is the highest VmHWM seen in the samples. The wait statistics
(`ru_maxrss`) raise it only when they exceed jobrun's own peak, because Linux
carries that peak over into the command. A command that ends before the first
sample, within about 5 seconds, has only `ru_maxrss`, so its peak may be
jobrun's own and not the command's.

Missing proc data skips a point. Other
platforms omit `resources`. No sampling failure changes the exit code.

## Agent

`jobrun agent` runs as
[`wozniak-agent.service`](https://github.com/kewldan/Wozniak/blob/main/deploy/systemd/wozniak-agent.service): a small
HTTP server with two read endpoints, `GET /healthz` and `GET /metrics`
([`api/agent.yaml`](https://github.com/kewldan/Wozniak/blob/main/api/agent.yaml)). The first answers the hostname, jobrun
version and start time, the second the [machine resource
metrics](#machine-resource-metrics). Every request needs the agent token. The agent
accepts no commands and runs as a throwaway system user without
capabilities and with a read-only file system. Open its port only to the
server.

## Demo jobs

[`examples/jobs`](https://github.com/kewldan/Wozniak/blob/main/examples/jobs) holds one command per demo job in
[`config/jobs.example.yaml`](https://github.com/kewldan/Wozniak/blob/main/config/jobs.example.yaml). Each file is named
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

## Telegram alerts

Set `WOZNIAK_TELEGRAM_BOT_TOKEN` and `WOZNIAK_TELEGRAM_CHAT_ID` in the
server's `.env`. Start a conversation with the bot or add it to the target
chat before enabling alerts. Recreate the server container after changing the
environment. The wrapper and agent do not need either value.

The server alerts on a failed job, a missing finish, or a missed start.
The message names the job and the time, and the run and a non-zero exit code
when there are any. The failure of a run that is no longer the latest is
announced too, unless the job already has an active problem. A
subsequent successful run sends a recovery message. Starting another run
leaves the previous problem active until success or a different problem.
PostgreSQL stores transitions and queued alerts across restarts. Preparing
a request leaves the alert queued. Just before dispatch, the server records
the start of the attempt in PostgreSQL. If it stops before that record is
written, the next worker can deliver the alert. After a
crash later than that the alert is not sent again, because it may already be out.
Failures the server sees are retried with a pause that grows from 5 s to 5 min:
without a connection to Telegram until it is back, and after an attempt with an
unknown outcome at most twice more, so a duplicate message is possible. A
Telegram rate limit returns the message to the queue for the time Telegram
asks. The server logs definitive rejections such as HTTP 401 or 403 and removes
those entries immediately. The worker prunes attempts that stay unconfirmed for
seven days at startup and once an hour.
An error while queuing an alert does not discard the accepted job event.
Delivery failures appear in the server logs.

## Machine resource metrics

The agent serves token-protected Prometheus text at `GET /metrics`.
On Linux it reads system uptime, load averages and memory from `/proc`, and
filesystem capacity from `statfs`. On other platforms it reports agent
uptime only. The root filesystem is always included on Linux. Add other
absolute paths with `WOZNIAK_AGENT_DISKS`, for example
`WOZNIAK_AGENT_DISKS=/var/lib/postgresql,/mnt/data`. Use paths readable by the
agent's systemd user. Restart the agent after changing its environment.

The server polls metrics alongside health and keeps the machine online when
an older agent lacks `/metrics` or when a metrics response is unusable.
`GET /api/v1/hosts/{host}/metrics` returns the last scrape and hourly or daily
averages. When a poll produces no new scrape, the panel labels the last
available readings as stale and keeps the history visible. Raw samples have a
30-day retention policy and aggregates have a 180-day retention policy.
The dashboard shows available memory, free disk space and load history
across the last 24 hours. An empty series has no measurements.
