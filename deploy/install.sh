#!/usr/bin/env bash
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
readonly repo
readonly env_file=/etc/wozniak/jobrun.env
readonly jobs_dir=/usr/local/lib/wozniak/jobs
readonly unit_dir=/etc/systemd/system
readonly go_image=golang:1.27.5-alpine3.25
tmp=""

readonly env_keys=(
  WOZNIAK_URL WOZNIAK_TOKEN
  WOZNIAK_AGENT_TOKEN WOZNIAK_AGENT_LISTEN WOZNIAK_AGENT_DISKS
  WOZNIAK_START_BUDGET WOZNIAK_FINISH_BUDGET WOZNIAK_RETRY_BACKOFF WOZNIAK_RETRY_MAX_BACKOFF
)

usage() {
  cat <<USAGE
Usage: sudo deploy/install.sh [--env-file FILE] [job-id...]

Installs jobrun, the demo job commands and the systemd units, then enables
a timer for each job ID (default: every command in examples/jobs).

Settings go to $env_file. The script reads these
names from the environment and from --env-file (the environment wins):
$(printf '  %s\n' "${env_keys[@]}")
Only the names that have a value are changed. Other lines and comments of
$env_file stay. A new file needs WOZNIAK_URL and WOZNIAK_TOKEN.

Pass tokens with --env-file: sudo logs the variables given on its command
line, and those named in --preserve-env, together with their values.

With WOZNIAK_AGENT_TOKEN in $env_file the script enables
wozniak-agent.service, which the server polls.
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

# env_value FILE KEY prints the last value of KEY, without surrounding quotes.
env_value() {
  local line value=""
  while IFS= read -r line || [[ -n "$line" ]]; do
    if [[ "$line" == "$2="* ]]; then
      value="${line#*=}"
      value="${value%$'\r'}"
    fi
  done <"$1"
  if [[ ${#value} -ge 2 && ( "$value" == \"*\" || "$value" == \'*\' ) ]]; then
    value="${value:1:${#value}-2}"
  fi
  printf '%s' "$value"
}

# load_settings FILE takes known names from a dotenv file unless they are set.
load_settings() {
  local key value
  [[ -f "$1" && -r "$1" ]] || die "cannot read $1"
  for key in "${env_keys[@]}"; do
    if [[ -z "${!key:-}" ]]; then
      value="$(env_value "$1" "$key")"
      printf -v "$key" '%s' "$value"
    fi
  done
}

# env_line KEY VALUE quotes a value only when systemd or sh would misread it.
env_line() {
  local value="$2"
  if [[ ! "$value" =~ ^[A-Za-z0-9_./:,@%+=-]*$ ]]; then
    value="${value//\\/\\\\}"
    value="${value//\"/\\\"}"
    value="${value//\$/\\\$}"
    value="${value//\`/\\\`}"
    value="\"$value\""
  fi
  printf '%s=%s\n' "$1" "$value"
}

# merge_env FILE SOURCE replaces FILE with SOURCE plus the settings that have a
# value now. Every other line of SOURCE is kept as it is.
merge_env() {
  local target="$1" source="$2" next key line written=" "
  next="$(mktemp "$(dirname "$target")/.jobrun.env.XXXXXX")"
  chmod 0600 "$next"
  while IFS= read -r line || [[ -n "$line" ]]; do
    for key in "${env_keys[@]}"; do
      if [[ "$line" == "$key="* && -n "${!key:-}" ]]; then
        # systemd takes the last of repeated names, so keep only one.
        if [[ "$written" != *" $key "* ]]; then
          env_line "$key" "${!key}"
          written+="$key "
        fi
        continue 2
      fi
    done
    printf '%s\n' "$line"
  done <"$source" >"$next"
  for key in "${env_keys[@]}"; do
    if [[ -n "${!key:-}" && "$written" != *" $key "* ]]; then
      env_line "$key" "${!key}"
    fi
  done >>"$next"
  mv -f "$next" "$target"
}

# write_env FILE applies the given settings, or creates FILE from the example.
write_env() {
  local target="$1" source="$1" key passed="" url token
  [[ -f "$target" ]] || source="$repo/config/jobrun.env.example"
  for key in "${env_keys[@]}"; do
    [[ -n "${!key:-}" ]] || continue
    passed=1
    [[ ! "${!key}" =~ [[:cntrl:]] ]] || die "$key must fit on one line"
    [[ "${!key}" != change-me* ]] || die "$key still has the example value"
  done

  if [[ -n "$passed" ]]; then
    url="${WOZNIAK_URL:-$(env_value "$source" WOZNIAK_URL)}"
    token="${WOZNIAK_TOKEN:-$(env_value "$source" WOZNIAK_TOKEN)}"
    [[ -n "$url" && -n "$token" ]] || die "$target needs both WOZNIAK_URL and WOZNIAK_TOKEN"
    merge_env "$target" "$source"
    echo "updated $target"
  elif [[ ! -f "$target" ]]; then
    merge_env "$target" "$source"
    echo "created $target from the example: set WOZNIAK_URL and WOZNIAK_TOKEN there" >&2
  fi
  chmod 0600 "$target"
}

main() {
  if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
    usage
    return
  fi
  [[ "$(id -u)" -eq 0 ]] || die "run as root"
  command -v systemctl >/dev/null || die "systemd is required"
  command -v flock >/dev/null || die "flock is required (util-linux)"

  local jobs=() path id
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --env-file)
        [[ $# -ge 2 ]] || die "--env-file needs a path"
        load_settings "$2"
        shift 2
        ;;
      -*) die "unknown option: $1" ;;
      *)
        jobs+=("$1")
        shift
        ;;
    esac
  done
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
  # Rename into place: a timer may start jobrun at any moment.
  install -m 0755 "$tmp/jobrun" /usr/local/bin/.jobrun.new
  mv -f /usr/local/bin/.jobrun.new /usr/local/bin/jobrun
  echo "installed /usr/local/bin/jobrun"

  install -d -m 0755 "$jobs_dir"
  for path in "$repo"/examples/jobs/*; do
    if [[ -x "$path" ]]; then
      install -m 0755 "$path" "$jobs_dir/"
    fi
  done
  echo "installed demo commands to $jobs_dir"

  install -d -m 0755 /etc/wozniak
  write_env "$env_file"
  chown root:root "$env_file"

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
    if systemctl is-enabled --quiet wozniak-agent.service; then
      systemctl disable --now wozniak-agent.service
    fi
    echo "agent not started: set WOZNIAK_AGENT_TOKEN (32+ characters) in $env_file and rerun" >&2
  fi
}

# Sourced by scripts/test_install.sh.
if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  main "$@"
fi
