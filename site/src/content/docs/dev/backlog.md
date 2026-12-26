---
title: Backlog
description: What is not done yet, why it matters and how to tell that it is done.
---

None of this is implemented. The order is the suggested priority; items that
need another one first say so.

| # | Item | Needs |
|---|------|-------|
| 1 | [Jobs and machines edited in the panel](#1-settings-in-the-panel) | 2 |
| 2 | [Sign-in through Keycloak, with roles](#2-sign-in-through-keycloak) | |
| 3 | [A token per machine](#3-a-token-per-machine) | 1, 2 |
| 4 | [Events that survive a long outage](#4-events-that-survive-a-long-outage) | |
| 5 | [Calendar schedules](#5-calendar-schedules) | |
| 6 | [Alerts about machines, mutes and more channels](#6-better-alerts) | |
| 7 | [Command output in the run details](#7-command-output) | 2 |
| 8 | [Which process loads the machine](#8-which-process-loads-the-machine) | |

## 1. Settings in the panel

**Now.** Jobs and machines live in `config/jobs.yaml`. The server reads it only
at startup, so a new deadline means SSH, an editor and a restart.

**Wanted.** Part of the settings moves to the panel:

| In the panel | Stays in files |
|--------------|----------------|
| Job name, `start_interval`, `max_duration`, margins | Database URL, all tokens |
| Adding and hiding a job | Listen address, ports |
| Machine list and addresses | Schedule and command of a job |
| Telegram chat, a test message, mutes | Telegram bot token |

The database becomes the source of these settings, and `jobs.yaml` fills it on
the first start. A job can also be marked as managed by the file: the panel then
shows it read-only, so a setup kept in Git keeps working.

**Done when**

- a changed deadline applies without a restart, and history stays;
- the API applies the same validation as the file does now;
- every change is stored with the author, the time and the old value;
- two people editing one job do not silently overwrite each other;
- a viewer cannot change anything, through the API either.

## 2. Sign-in through Keycloak

**Now.** The panel has no sign-in. [Basic auth in
nginx](/Wozniak/guide/access/) closes it with a password, without roles.

**Wanted.** OpenID Connect, with Keycloak as the reference provider. Any other
provider that supports the protocol should work too. Two roles: a viewer reads,
an admin also changes settings.

A possible first step is [oauth2-proxy](https://oauth2-proxy.github.io/oauth2-proxy/)
in front of nginx: it needs no code in Wozniak and gives single sign-on, but
roles still have to be checked by the server.

`jobrun` and the agent keep their tokens: a job must not depend on a sign-in
service.

**Done when**

- an anonymous request to the panel or to the read API is rejected;
- the role comes from the provider, and the server checks it on every request;
- signing out ends the session;
- events are accepted while Keycloak is down;
- the setup without a provider still works.

## 3. A token per machine

**Now.** One `WOZNIAK_TOKEN` can report any job from any machine. Replacing it
means touching every machine at once.

**Wanted.** An admin issues and revokes tokens in the panel. A token belongs to
a machine and may be limited to certain jobs. The server stores only a hash.

**Done when**

- an event for a job outside the token's list is rejected;
- revoking one token does not affect other machines;
- the panel shows when each token was last used.

## 4. Events that survive a long outage

**Now.** An event is lost once `jobrun` runs out of its delivery budget, a
minute by default for the finish.

**Wanted.** A bounded queue on disk. Undelivered events are sent later with the
same `run_id`, which the server already treats as a safe retry.

**Done when**

- after an outage longer than the budget and a reboot, the run has one record
  with both events;
- a full disk or a broken queue never stops the command;
- events that arrive hours late do not raise false alerts.

## 5. Calendar schedules

**Now.** The server knows intervals. A job that runs on weekdays needs
`start_interval: 72h`, so a start missed on Tuesday is noticed only on Thursday.

**Wanted.** A cron expression with a time zone as an alternative to
`start_interval`.

**Done when**

- a weekday job raises no alert at the weekend and does raise one on Tuesday;
- the switch to and from daylight saving time is covered by tests.

## 6. Better alerts

**Now.** Alerts are about jobs and go to one Telegram chat. A machine that is
down is visible only in the panel.

**Wanted**

- alerts for a machine that stops answering and comes back;
- a mute for a job or a machine until a given time, for planned work;
- a webhook and e-mail next to Telegram, with a choice per job.

**Done when** a muted job stays silent, its real state is still visible in the
panel, and a problem that outlives the mute is announced.

## 7. Command output

**Now.** The panel shows the exit code and suggests `journalctl` on the machine.

**Wanted.** `jobrun` sends the last lines of stderr with a failed run, and the
panel shows them. Off by default: the output can contain secrets and personal
data. That is also why it waits for the sign-in.

**Done when** the size is limited on both sides, known tokens are masked, and
the command's own output does not change.

## 8. Which process loads the machine

**Now.** The agent reports load, memory and disks of the machine. CPU and
memory of a run cover only the direct command, not its children.

**Wanted.** The heaviest processes of a machine at the moment of the poll, and
run totals for the whole process group from its cgroup.

**Done when** a `stress` run shows up in the panel by name, and a child process
counts towards the run that started it.
