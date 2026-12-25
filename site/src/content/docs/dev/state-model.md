---
title: State model
description: How the server turns events and deadlines into run statuses and job states.
---

How the server turns events and deadlines into run statuses and job states.
Names match `RunStatus` and `JobState` in [`api/openapi.yaml`](https://github.com/kewldan/Wozniak/blob/main/api/openapi.yaml).

## Clocks

- Deadlines and states use **server time**: `received_at` of each event and
  the current time `now`.
- `occurred_at` from jobrun is for display only.
- `duration_ms` is measured by jobrun.

## Inputs

| Name | Meaning |
|------|---------|
| `I`, `D`, `G`, `R` | Job settings: `start_interval`, `max_duration`, `start_grace`, `finish_grace` |
| `M` | `monitoring_since`: when the server started watching the job |
| `S`, `F` | `received_at` of a run's start and finish; either may be missing |

## Run status

`finish_due_at = S + D + R` (none without a start).

| Start | Finish | Status | `late` |
|-------|--------|--------|--------|
| yes | no, `now <= finish_due_at` | `running` | false |
| yes | no, `now > finish_due_at` | `finish_overdue` | true |
| any | yes, exit 0 | `succeeded` | `F > finish_due_at` (false without a start) |
| any | yes, exit ≠ 0 | `failed` | same |

- A finish always wins: a `finish_overdue` run becomes `succeeded`/`failed`
  with `late: true`.
- `duration_ms` is shown only when both events exist.
- A run without a finish stays `finish_overdue` forever: a missing finish
  does not prove the command is still running.

## Job state

The latest run `L` is the one first seen last. The last activity `A` is the
latest `S` among runs, or `F` for runs without a start: a lost start does
not prove the command did not run.

`next_start_due_at = max(A, M) + I + G`

`M` counts when there are no runs, and after a removed job comes back: its
old runs do not make it overdue right away.

`D + R` may exceed `I + G`. A run then holds back the next start while it is
within its own limit. If `L` finished in time but after the deadline above,
the next start is counted from its finish: `next_start_due_at = F + I + G`.

`L` is *abandoned* when it is `finish_overdue` and was first seen before `M`:
the server rejects events of a removed job, so its finish may have been lost.

The first matching rule wins:

1. `L` is `finish_overdue` and not abandoned → `finish_overdue`
2. `now > next_start_due_at` and `L` is not `running` → `start_overdue`
3. no runs, or `L` is abandoned → `pending`
4. otherwise → status of `L` (`running`, `succeeded`, `failed`)

Rule 1 beats rule 2: a hung run blocks the next starts (`flock`), so the
hang is the root cause. The same lock is why a run within its limit is not a
missed start.

`state_since` is the moment the state changed: `received_at` for an event,
the deadline itself for a time-based change. `pending` with an abandoned run
dates from `M`, or from the run's finish deadline if that came later. A restart does not change it:
states are recomputed from the database with the same rules.

Settings changes apply to all deadlines from the next evaluation. The
`late` mark of a finished run is fixed when its finish arrives and does not
change afterwards. A repeated event changes nothing.

## Examples

All with `I = 5m`, `D = 1m`, `G = 1m`, `M = 10:00:00`, and `R = 0s`
unless the row says otherwise. Times are server times. Each row is one
test: apply the events, evaluate at `now`.

| # | Events | `now` | Run | `late` | Job | `next_start_due_at` |
|---|--------|-------|-----|--------|-----|---------------------|
| 1 | — | 10:06:00 | — | — | `pending` | 10:06:00 |
| 2 | — | 10:06:01 | — | — | `start_overdue` since 10:06:00 | 10:06:00 |
| 3 | start 10:03 | 10:03:30 | `running` | false | `running` | 10:09:00 |
| 4 | start 10:03, finish 10:03:40 exit 0 | 10:04 | `succeeded` | false | `succeeded` | 10:09:00 |
| 5 | start 10:03, finish 10:03:40 exit 2 | 10:04 | `failed` | false | `failed` | 10:09:00 |
| 6 | start 10:03 | 10:04:00 | `running` | false | `running` | 10:09:00 |
| 7 | start 10:03 | 10:04:01 | `finish_overdue` | true | `finish_overdue` since 10:04:00 | 10:09:00 |
| 8 | start 10:03, finish 10:05 exit 0 | 10:05 | `succeeded` | true | `succeeded` | 10:09:00 |
| 9 | start 10:03 | 10:09:01 | `finish_overdue` | true | `finish_overdue` (rule 1) | 10:09:00 |
| 10 | start 10:03, finish 10:03:40 exit 0 | 10:09:01 | `succeeded` | false | `start_overdue` since 10:09:00 | 10:09:00 |
| 11 | as 10, then start 10:10 | 10:10 | new run `running` | false | `running` | 10:16:00 |
| 12 | finish 10:08 exit 0, no start | 10:08 | `succeeded`, no duration | false | `succeeded` | 10:14:00 |
| 13 | finish 10:03:05 exit 0, then start 10:03:06 | 10:04 | `succeeded` | false | `succeeded` | 10:09:06 |
| 14 | as 4, plus a repeated finish 10:03:45 | 10:04 | unchanged | false | `succeeded` | 10:09:00 |
| 15 | as 7, server down 10:03:30–10:05 | 10:05 | `finish_overdue` | true | `finish_overdue` since 10:04:00 | 10:09:00 |
| 16 | `R = 30s`, start 10:03 | 10:04:30 | `running` | false | `running` | 10:09:00 |
| 17 | `R = 30s`, start 10:03 | 10:04:31 | `finish_overdue` | true | `finish_overdue` since 10:04:30 | 10:09:00 |
| 18 | `R = 30s`, start 10:03, finish 10:04:20 exit 0 | 10:05 | `succeeded` | false | `succeeded` | 10:09:00 |
| 19 | `R = 30s`, start 10:03, finish 10:04:40 exit 0 | 10:05 | `succeeded` | true | `succeeded` | 10:09:00 |

`R` moves only the finish deadline: `next_start_due_at` stays the same.

A run that may last longer than the interval, `D = 10m`:

| # | Events | `now` | Run | `late` | Job | `next_start_due_at` |
|---|--------|-------|-----|--------|-----|---------------------|
| 20 | start 10:00 | 10:06:01 | `running` | false | `running` | 10:06:00 |
| 21 | start 10:00 | 10:10:01 | `finish_overdue` | true | `finish_overdue` since 10:10:00 | 10:06:00 |
| 22 | start 10:00, finish 10:09 exit 0 | 10:09 | `succeeded` | false | `succeeded` | 10:15:00 |
| 23 | start 10:00, finish 10:11 exit 0 | 10:11 | `succeeded` | true | `start_overdue` since 10:06:00 | 10:06:00 |

A removed job that came back at `M` = 10:00, `D = 1m`:

| # | Events | `now` | Run | `late` | Job | `next_start_due_at` |
|---|--------|-------|-----|--------|-----|---------------------|
| 24 | start 09:00 | 10:00:01 | `finish_overdue` | true | `pending` since 10:00:00 | 10:06:00 |
| 25 | start 09:00 | 10:06:01 | `finish_overdue` | true | `start_overdue` since 10:06:00 | 10:06:00 |

## Alerts

The server remembers one active problem per job: `failed`, `finish_overdue`
or `start_overdue`, and when it began. A new state is compared with it:

- **Another problem** → alert, and it becomes the active one. The same problem
  again is silent.
- **`succeeded`** → recovery alert, and the problem is cleared.
- **`pending`, `running`** → nothing: they prove neither a problem nor a
  recovery.
- `failed` and `succeeded` are announced only if the run finished after the
  active problem began. A longer `start_interval` can bring back the state of
  an old run; the problem is updated then without a message.
- A failed run that the job state does not show is announced too: one that is
  not `L` (if the job has no active problem), or one that ended after the next
  start was due.
- Removing a job forgets its problem and its waiting alerts.

The decision is made under the job's row lock from the state at that moment,
both when an event is stored and in the periodic check, so the two cannot
announce the same change twice.
