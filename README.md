# Wozniak — scheduled job run monitoring

Wozniak tells you whether periodic jobs (backups, data exports, reports) run
on time and succeed.

A small wrapper (`jobrun`) runs a command, reports its start and finish to a
central server, and keeps the command's exit code. The server stores the run
history and detects failures, missing finish confirmations and missed starts.
A web panel shows the current state of every job, and Telegram brings the
alerts.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="site/src/assets/screens/journal-dark.png">
  <img src="site/src/assets/screens/journal-light.png" alt="The panel: jobs with problems first, details of the selected one on the right">
</picture>

```mermaid
flowchart LR
  timer["systemd timer or cron"] --> jobrun --> command["your command"]
  jobrun -- "start, finish" --> server["server (Go)"]
  server --> db[("PostgreSQL + TimescaleDB")]
  server --> panel["panel (Next.js)"]
  server --> telegram["Telegram"]
```

## Quick start

On Ubuntu 24.04 with [Docker Engine and Compose](CONTRIBUTING.md#linux-ubuntu-2404-docker-engine):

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
docker compose up -d --build
```

The panel opens at `http://<vm-address>:8080`. Start the demo jobs on systemd
timers:

```sh
sudo WOZNIAK_URL=http://localhost:8080 deploy/install.sh --env-file .env
```

Then [add your own job](site/src/content/docs/guide/add-job.md).

## Documentation

**For users, in Russian**

| Page | What is inside |
|------|----------------|
| [Быстрый старт](site/src/content/docs/guide/quick-start.md) | Installation step by step and the demo jobs |
| [Подключить свою задачу](site/src/content/docs/guide/add-job.md) | systemd, cron or by hand |
| [Как читать панель](site/src/content/docs/guide/panel.mdx) | Screens, filters, settings |
| [Что делать, если…](site/src/content/docs/guide/states/index.md) | Causes and checks for every state |
| [Закрыть панель паролем](site/src/content/docs/guide/access.md) | Basic auth in nginx |
| [Telegram](site/src/content/docs/guide/telegram.md), [машины](site/src/content/docs/guide/machines.md), [обновление](site/src/content/docs/guide/update.md), [частые проблемы](site/src/content/docs/guide/troubleshooting.md) | Everything else |

**For developers**

| Page | What is inside |
|------|----------------|
| [Architecture](site/src/content/docs/dev/architecture.md) | Components, the path of an event, decisions |
| [State model](site/src/content/docs/dev/state-model.md) | Exact rules for states, deadlines and alerts |
| [HTTP API](api/README.md) | Event format, errors, examples, code generation |
| [Configuration](site/src/content/docs/dev/configuration.md) | Every setting |
| [Database](site/src/content/docs/dev/database.md) | Tables, retention, migrations |
| [Testing](site/src/content/docs/dev/testing.md), [test stand](site/src/content/docs/dev/stand.md) | Scenarios and deployment |
| [Backlog](site/src/content/docs/dev/backlog.md) | What is planned and when it counts as done |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Development environment and workflow |

The same pages with search are a site: `make docs-dev`.

## Limits

- **Monitoring only.** systemd or cron starts the jobs, and the panel is read-only.
- **No sign-in in the panel** and no HTTPS of its own. Outside a trusted network
  put it behind a proxy and turn on [basic auth](site/src/content/docs/guide/access.md).
- **One token for all jobs.** Any machine that has it can report any job.
- **Intervals, not calendars.** Pick a `start_interval` that covers the longest gap.
- **Undelivered events are lost** once `jobrun` runs out of its time budget. The
  command itself always runs.
- **A skipped start or a killed wrapper is silent.** The server notices it by the deadline.
- **CPU and memory are approximate**, on Linux only and without child processes.
- **One server, one database.** Backups are up to you.

What we want to change is in the [backlog](site/src/content/docs/dev/backlog.md).

## Team

| Name          | GitHub nickname | Responsibility scope |
| ------------- | --------------- | -------------------- |
| Fedor Fomenko | MrFome14        | Frontend development      |
| Petr Khrapov | k7ndcat        | Backend development     |
| Maria Shushpanova | Kalaymaga | Backend development |
