#!/usr/bin/env bash
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
readonly repo
readonly env_file=/etc/wozniak/jobrun.env
readonly jobs_dir=/usr/local/lib/wozniak/jobs
readonly unit_dir=/etc/systemd/system
readonly go_image=golang:1.27.5-alpine3.25
tmp=""

usage() {
  cat <<USAGE
Usage: sudo deploy/install.sh [job-id...]

Installs jobrun, the demo job commands and the systemd units, then enables
a timer for each job ID (default: every command in examples/jobs).

Set WOZNIAK_URL and WOZNIAK_TOKEN to write $env_file.
Also set WOZNIAK_AGENT_TOKEN (and WOZNIAK_AGENT_LISTEN, default
127.0.0.1:9105) to run the agent the server polls. Set WOZNIAK_AGENT_DISKS
to a comma-separated list of extra paths. The root filesystem is always included.
With a token in $env_file the script enables wozniak-agent.service.
Set JOBRUN_BIN to install a prebuilt jobrun instead of building it.
USAGE
}

die() {
  echo "install: $*" >&2
  exit 1
}

build_jobrun() {
  local out="$1" version ldflags
  version="$(git -C "$repo" describe --tags --always --dirty 2>/dev/null || echo dev)"
  ldflags="-s -w -X main.version=$version"
  if [[ -n "${JOBRUN_BIN:-}" ]]; then
    install -m 0755 "$JOBRUN_BIN" "$out/jobrun"
  elif command -v go >/dev/null; then
    (cd "$repo" && CGO_ENABLED=0 go build -trimpath -ldflags="$ldflags" -o "$out/jobrun" ./cmd/jobrun)
  elif command -v docker >/dev/null; then
    docker run --rm -v "$repo:/src:ro" -v "$out:/out" -w /src -e CGO_ENABLED=0 \
      -e GOFLAGS=-buildvcs=false "$go_image" \
      go build -trimpath -ldflags="$ldflags" -o /out/jobrun ./cmd/jobrun
  else
    die "need Go, Docker or JOBRUN_BIN to get jobrun"
  fi
}

write_env() {
  install -d -m 0755 /etc/wozniak
  if [[ "${WOZNIAK_AGENT_DISKS:-}" == *$'\n'* || "${WOZNIAK_AGENT_DISKS:-}" == *$'\r'* ]]; then
    die "WOZNIAK_AGENT_DISKS must fit on one line"
  fi
  if [[ -n "${WOZNIAK_URL:-}" && -n "${WOZNIAK_TOKEN:-}" ]]; then
    local next
    next="$(mktemp /etc/wozniak/.jobrun.env.XXXXXX)"
    printf 'WOZNIAK_URL=%s\nWOZNIAK_TOKEN=%s\n' "$WOZNIAK_URL" "$WOZNIAK_TOKEN" >"$next"
    if [[ -n "${WOZNIAK_AGENT_TOKEN:-}" ]]; then
      printf 'WOZNIAK_AGENT_TOKEN=%s\nWOZNIAK_AGENT_LISTEN=%s\n' \
        "$WOZNIAK_AGENT_TOKEN" "${WOZNIAK_AGENT_LISTEN:-127.0.0.1:9105}" >>"$next"
    fi
    if [[ -n "${WOZNIAK_AGENT_DISKS:-}" ]]; then
      printf 'WOZNIAK_AGENT_DISKS=%s\n' "$WOZNIAK_AGENT_DISKS" >>"$next"
    fi
    chown root:root "$next"
    chmod 0600 "$next"
    mv -f "$next" "$env_file"
    echo "wrote $env_file"
  elif [[ -n "${WOZNIAK_URL:-}" || -n "${WOZNIAK_TOKEN:-}" ]]; then
    die "set both WOZNIAK_URL and WOZNIAK_TOKEN, or neither"
  elif [[ ! -f "$env_file" ]]; then
    install -m 0600 "$repo/config/jobrun.env.example" "$env_file"
    echo "created $env_file from the example: set WOZNIAK_URL and WOZNIAK_TOKEN there" >&2
  fi
  chown root:root "$env_file"
  chmod 0600 "$env_file"
}

main() {
  if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
    usage
    return
  fi
  [[ "$(id -u)" -eq 0 ]] || die "run as root"
  command -v systemctl >/dev/null || die "systemd is required"
  command -v flock >/dev/null || die "flock is required (util-linux)"

  local jobs=("$@") path id
  if [[ ${#jobs[@]} -eq 0 ]]; then
    for path in "$repo"/examples/jobs/*; do
      if [[ -x "$path" ]]; then
        jobs+=("$(basename "$path")")
      fi
    done
  fi
  for id in "${jobs[@]}"; do
    [[ "$id" =~ ^[a-z0-9][a-z0-9_-]{0,62}$ ]] || die "invalid job ID: $id"
    [[ -x "$repo/examples/jobs/$id" || -x "$jobs_dir/$id" ]] || die "no command for $id in examples/jobs or $jobs_dir"
  done

  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  build_jobrun "$tmp"
  install -m 0755 "$tmp/jobrun" /usr/local/bin/jobrun
  echo "installed /usr/local/bin/jobrun"

  install -d -m 0755 "$jobs_dir"
  for path in "$repo"/examples/jobs/*; do
    if [[ -x "$path" ]]; then
      install -m 0755 "$path" "$jobs_dir/"
    fi
  done
  echo "installed demo commands to $jobs_dir"

  write_env

  install -m 0644 "$repo/deploy/systemd/jobrun@.service" "$repo/deploy/systemd/jobrun@.timer" \
    "$repo/deploy/systemd/wozniak-agent.service" "$unit_dir/"
  systemctl daemon-reload
  for id in "${jobs[@]}"; do
    systemctl enable --now "jobrun@$id.timer"
  done
  systemctl list-timers 'jobrun@*' --no-pager

  if grep -Eq '^WOZNIAK_AGENT_TOKEN=.{32,}$' "$env_file"; then
    systemctl enable wozniak-agent.service
    systemctl restart wozniak-agent.service
    systemctl --no-pager --lines=3 status wozniak-agent.service || true
  else
    echo "agent not started: set WOZNIAK_AGENT_TOKEN (32+ characters) in $env_file and rerun" >&2
  fi
}

main "$@"
