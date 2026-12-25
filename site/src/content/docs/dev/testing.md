---
title: Testing
description: Unit and database tests, the end-to-end scenario and manual checks.
---

## Unit and database tests

```sh
go test ./...
```

Tests that need PostgreSQL with TimescaleDB run only when
`WOZNIAK_TEST_DATABASE_URL` is set; without it they are skipped.

Signal tests start the test binary as `jobrun` in a process of its own. The
Ctrl+C test also needs `python3` for a pseudo-terminal and is skipped without it.

`make shell-test` checks how `deploy/install.sh` updates `jobrun.env`, in a
temporary directory and without root. `make shell-lint` runs shellcheck.

CI also builds `jobrun` for every supported platform, checks that generated
code is up to date, starts the stack by the quick start, installs the systemd
units on the runner and runs the scenario below.

## End-to-end scenario

[`scripts/e2e.sh`](https://github.com/kewldan/Wozniak/blob/main/scripts/e2e.sh) (`make e2e`) checks every job state
against a live stack. It starts its own Compose project `wozniak-e2e` (`db`
and `server` on `127.0.0.1:18090`) with its own volume, token and short
deadlines, so it does not touch the main stack. The project, its volume and
image are removed at the end; `E2E_KEEP=1` keeps them and their settings for a
look and prints how to remove them. The next run starts clean in any case.

Requirements: Docker with Compose, `curl`, `python3`, `openssl`, and Go or
Docker to build `jobrun` (`JOBRUN_BIN=path` uses a prebuilt one).
`E2E_PORT` and `E2E_AGENT_PORT` change the ports. The exit code is `0` only
when every check passes.

| Job | `start_interval` | `max_duration` | `start_grace` | `finish_grace` |
|-----|------------------|----------------|---------------|----------------|
| `e2e-ok`, `e2e-fail`, `e2e-offline` | 60s | 5s | 5s (`defaults`) | 0s |
| `e2e-slow` | 60s | 3s | 5s (`defaults`) | 0s |
| `e2e-graced` | 60s | 2s | 5s (`defaults`) | 3s |
| `e2e-timer` | 10s | 5s | 2s | 0s |

Machines: `e2e-agent` is `jobrun agent` started by the script on
`0.0.0.0:19105`, `e2e-lost` is `192.0.2.1:9105` (a documentation address
that never answers). The server polls them every second.

| # | Scenario | Expected |
|---|----------|----------|
| 1 | `e2e-ok` exits `0` | job and run `succeeded`, `late: false` |
| 2 | `e2e-fail` prints to stderr, exits `3` | `failed`, `exit_code: 3`, message `command exited with code 3` |
| 3 | `e2e-slow` sleeps 6 s | while running: `finish_overdue`, `late: true`, no `finished_at`; after: `succeeded`, `late: true` |
| 4 | `e2e-graced` sleeps 3.5 s | API shows `finish_grace_seconds: 3` and `start_grace_seconds: 5` from `defaults`; past `max_duration` still `running`, `late: false`; after: `succeeded`, `late: false` |
| 5 | `e2e-timer` runs once, then never again (a stopped timer) | after 12 s: `start_overdue`, `state_since` equals `next_start_due_at` |
| 6 | server stopped while `e2e-offline` runs `sleep 4; exit 7` | jobrun exits `7` after its finish budget (5 s here) and prints `cannot report finish`; run keeps no finish and turns `finish_overdue` |
| 7 | agent started, request without token, agent stopped, agent started again | `e2e-agent` `online` with version `dev`; `401`; `agent_down` with `connection refused`, `last_seen_at` kept, logged; `online` again. `e2e-lost` `unreachable`, `last_seen_at: null` |
| 8 | `docker compose down` and `up` after the timer's last run | last run of every job, run count and `monitoring_since` unchanged; `e2e-lost` still `unreachable`; checker logs `e2e-timer` → `start_overdue` after the restart |

Timers on the stand itself (`jobrun@<id>.timer`, [vm.md](/Wozniak/dev/stand/#jobs-on-the-host))
are checked by hand: `systemctl stop jobrun@demo-success.timer` turns the job
`start_overdue` 6 minutes after its last start.

## Results

| Date | Host | Result | Time |
|------|------|--------|------|
| 2026-12-09 | m3105 (Debian 13, Docker, no Go) | 30 passed, 0 failed | 1 min 13 s |
| 2026-12-09 | macOS 27, OrbStack, Go 1.27 | 30 passed, 0 failed | 1 min |
| 2026-12-10 | macOS 27, OrbStack, Go 1.27 | 42 passed, 0 failed | 1 min 11 s |
| 2026-12-11 | macOS 27, OrbStack, Go 1.27 | 37 passed, 0 failed | 1 min 8 s |
| 2026-12-12 | macOS arm64, OrbStack, Go 1.27.4 (cross-built jobrun) | 30 passed, 0 failed | — |

### Bug bash, 2026-12-12 (#38)

- Ran the scenarios above with the standard Docker build and repeated
  them with a locally built Linux server. Both runs passed all 30 checks.
- With the real API and the example jobs, opened the dashboard, checked
  success, failure and pending states, then followed the failed job to its
  history and run details. Both events were visible, with exit code 3 and
  `command exited with code 3` on finish.
- In the Linux workspace, ran `jobrun demo-success -- sleep 6`. The run
  metrics endpoint returned a sample at 5001 ms and the job trend included
  CPU time, average CPU and peak RSS. Timing and memory vary by host.

## Verify Telegram delivery on a phone

Use a demo Compose stack with the example jobs, no active timers for
`demo-failure`, and a private test chat. Other overdue jobs may also send
alerts. Follow [Telegram setup](/Wozniak/dev/configuration/#telegram-alerts) first.
From the repository root, prepare the wrapper and establish a healthy
baseline (this may itself send a recovery if the job was already failing).

```sh
docker compose up -d --force-recreate server
make build
export WOZNIAK_URL=http://localhost:8080
export WOZNIAK_TOKEN="$(sed -n 's/^WOZNIAK_TOKEN=//p' .env)"
bin/jobrun demo-failure -- true
```

Wait for the panel to show success and any previous alerts to arrive.
Complete the following steps within the six-minute start deadline.
Check only messages for `demo-failure`.

1. Run `bin/jobrun demo-failure -- examples/jobs/demo-failure`. Exit code
   3 is expected. Check for one «Ошибка выполнения задания» on the phone.
2. Run `docker compose restart server`, wait for the panel to reconnect,
   then repeat the failing command. Verify a new failed run in the history
   and no second failure message.
3. Run `bin/jobrun demo-failure -- true`. Verify one «Задание восстановилось»
   message. Repeat the successful command and check that the phone still
   shows exactly one failure and one recovery since the baseline.

If history is missing a run, check the wrapper's stderr and the URL and
token. If history is correct but the phone is silent, check
`docker compose logs --since 10m server` for delivery errors. Record the
two message times and the result of the restart check in the issue.
Keep tokens and chat identifiers out of the report.
