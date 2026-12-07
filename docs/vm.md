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
NEXT_PUBLIC_API_MODE=mock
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
