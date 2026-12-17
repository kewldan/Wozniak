# Test stand

The shared test stand runs the full stack (TimescaleDB, server, web panel,
nginx) on a Linux host with Docker:

- URL: <https://wozniak.m3105.ru>
- Health: <https://wozniak.m3105.ru/api/v1/health>
- Host: `m3105`, checkout in `/root/wozniak`

The host already runs Traefik on ports 80 and 443, so the stack publishes no
ports. [`deploy/traefik/compose.yaml`](../deploy/traefik/compose.yaml) attaches
nginx to the Traefik network and adds the router labels; Traefik issues the
Let's Encrypt certificate.

On a host without Traefik skip the override: nginx then listens on
`WOZNIAK_HTTP_PORT` (default `8080`), as in the Dev Container.

## Requirements

- Linux with Docker Engine and the Compose plugin: see
  [Linux (Ubuntu 24.04): Docker Engine](../CONTRIBUTING.md#linux-ubuntu-2404-docker-engine).
- Clock synchronized: `timedatectl` shows `System clock synchronized: yes`.
  All deadlines are computed from server time.
- Docker starts on boot: `systemctl is-enabled docker` shows `enabled`.
- For the Traefik setup: a Traefik container with the Docker provider, an
  external network for it and an ACME certificate resolver, plus a DNS A record
  for the stand's domain pointing at the host.

## Deploy

```sh
git clone https://github.com/kewldan/Wozniak.git /root/wozniak
cd /root/wozniak
cp config/jobs.example.yaml config/jobs.yaml
umask 077
cat > .env <<EOF
COMPOSE_FILE=compose.yaml:deploy/traefik/compose.yaml
POSTGRES_USER=wozniak
POSTGRES_PASSWORD=$(openssl rand -hex 24)
POSTGRES_DB=wozniak
WOZNIAK_TOKEN=$(openssl rand -hex 32)
WOZNIAK_AGENT_TOKEN=$(openssl rand -hex 32)
NEXT_PUBLIC_API_MODE=real
WOZNIAK_DOMAIN=wozniak.m3105.ru
EOF
docker compose up -d --build
```

`COMPOSE_FILE` makes plain `docker compose …` commands use the override.

| Variable | Default | Meaning |
|----------|---------|---------|
| `WOZNIAK_DOMAIN` | required | Host name routed to the stand |
| `TRAEFIK_NETWORK` | `virtual-hosts` | External network Traefik watches |
| `TRAEFIK_CERT_RESOLVER` | `myresolver` | Traefik ACME resolver name |

Create the DNS record before the first `up`. Traefik does not retry a failed
certificate request until the router configuration changes.

## Update

```sh
cd /root/wozniak
git pull
docker compose up -d --build
```

## Check

```sh
curl -s https://wozniak.m3105.ru/api/v1/health
docker compose ps
docker compose logs server --tail 20
```

The server log shows every job state change, for example
`job demo-success: pending -> succeeded since …`.

Data lives in the `wozniak_db-data` volume and survives
`docker compose down` and `up`. `docker compose down -v` deletes it.

All containers use `restart: unless-stopped`, so the stack comes back after a
host reboot.

## Sending events

The sender token is `WOZNIAK_TOKEN` from `/root/wozniak/.env`. Point `jobrun`
at the stand with `WOZNIAK_URL=https://wozniak.m3105.ru`.

## Jobs on the host

The demo jobs run on the stand host itself: systemd timers start them through
`jobrun`, which reports to the server over HTTPS. Requirements: systemd,
`flock` (util-linux) and either Go or Docker to build `jobrun`.

### Install

```sh
cd /root/wozniak
sudo WOZNIAK_URL=https://wozniak.m3105.ru \
  WOZNIAK_TOKEN="$(sed -n 's/^WOZNIAK_TOKEN=//p' .env)" \
  WOZNIAK_AGENT_TOKEN="$(sed -n 's/^WOZNIAK_AGENT_TOKEN=//p' .env)" \
  WOZNIAK_AGENT_LISTEN="$(ip -4 -o addr show docker0 | awk '{split($4, a, "/"); print a[1]}'):9105" \
  deploy/install.sh
```

The agent listens on the `docker0` address, where the server container
reaches the host as `host.docker.internal`; the `hosts` entry in
`config/jobs.yaml` names this machine by its `hostname`.

[`deploy/install.sh`](../deploy/install.sh) is safe to rerun; it never
disables timers enabled before. It:

1. Builds `jobrun` (with Go, or in a `golang` container) and installs it as
   `/usr/local/bin/jobrun`. `JOBRUN_BIN=path` installs a prebuilt binary.
2. Copies [`examples/jobs`](../examples/jobs) to `/usr/local/lib/wozniak/jobs`.
3. Writes `/etc/wozniak/jobrun.env` (root, `0600`, replaced atomically) when
   `WOZNIAK_URL` and `WOZNIAK_TOKEN` are set; one without the other is an
   error. Without them it keeps the existing file, or creates one from the
   example for you to edit.
4. Installs [`jobrun@.service`](../deploy/systemd/jobrun@.service) and
   [`jobrun@.timer`](../deploy/systemd/jobrun@.timer) and enables
   `jobrun@<id>.timer` for every demo job. Pass job IDs to enable only those:
   `deploy/install.sh demo-success`.
5. Installs [`wozniak-agent.service`](../deploy/systemd/wozniak-agent.service)
   and, when `/etc/wozniak/jobrun.env` has `WOZNIAK_AGENT_TOKEN`, enables and
   restarts it. `jobrun` is built with `git describe` as its version, shown
   in the panel.

The timer fires every 5 minutes on the clock (`*:00`, `*:05`, …), matching
`start_interval: 5m` in the jobs file. `flock --nonblock` on
`/run/lock/wozniak-<id>.lock` keeps one run per job: a second start while one
is running exits at once with code `1` and sends no events.

### Run and inspect

```sh
systemctl list-timers 'jobrun@*'
sudo systemctl start jobrun@demo-failure.service
journalctl -u jobrun@demo-failure.service -n 20
```

`systemctl start` waits for the command to finish. The job's stdout and
stderr go to the journal under `wozniak-<id>`.

Direct run with the same lock and settings:

```sh
sudo sh -c 'set -a; . /etc/wozniak/jobrun.env; exec flock --nonblock \
  /run/lock/wozniak-demo-success.lock \
  jobrun demo-success -- /usr/local/lib/wozniak/jobs/demo-success'
```

### Change or stop a schedule

Another interval for one job, for example daily at 03:00:

```sh
sudo systemctl edit jobrun@nightly-backup.timer
```

```ini
[Timer]
OnCalendar=
OnCalendar=*-*-* 03:00:00
```

Keep `start_interval` in `config/jobs.yaml` in step with the timer.

`sudo systemctl stop jobrun@demo-success.timer` stops the starts: after
`start_interval` plus `start_grace` the panel shows `start_overdue`.
`systemctl disable --now` also keeps it off after a reboot.
