#!/usr/bin/env bash
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
readonly repo
readonly port="${E2E_PORT:-18090}"
readonly agent_port="${E2E_AGENT_PORT:-19105}"
readonly base="http://127.0.0.1:$port/api/v1"
readonly project=wozniak-e2e
readonly go_image=golang:1.27.5-alpine3.25
tmp=""
jobrun=""
agent_pid=""
agent_token=""
passed=0
failed=0

usage() {
  cat <<USAGE
Usage: scripts/e2e.sh

Starts a separate Compose project ($project: db and server on 127.0.0.1:$port)
with short job deadlines, drives jobrun through every job state and checks
the API answers. Runs a jobrun agent on 0.0.0.0:$agent_port for the server
to poll. Removes the project and its volume at the end.

Needs Docker with Compose, curl, python3, and Go or Docker to build jobrun
(or JOBRUN_BIN). E2E_PORT and E2E_AGENT_PORT change the ports, E2E_KEEP=1
keeps the stack and its settings until the next run.
USAGE
}

log() { printf '\n== %s\n' "$*"; }

check() {
  local what="$1" got="$2" want="$3"
  if [[ "$got" == "$want" ]]; then
    printf '  ok    %s: %s\n' "$what" "$got"
    passed=$((passed + 1))
  else
    printf '  FAIL  %s: got %s, want %s\n' "$what" "$got" "$want"
    failed=$((failed + 1))
  fi
}

compose() {
  docker compose -p "$project" --env-file "$tmp/env" \
    -f "$repo/compose.yaml" -f "$tmp/override.yaml" "$@"
}

field() {
  python3 -c '
import json, sys
value = json.load(sys.stdin)
for key in sys.argv[1].split("."):
    value = value[int(key)] if isinstance(value, list) else value[key]
if value is None:
    print("null")
elif isinstance(value, bool):
    print(str(value).lower())
else:
    print(value)
' "$1"
}

api() { curl -fsS "$base$1"; }
job() { api "/jobs/$1" | field "$2"; }
host() { api "/hosts/$1" | field "$2"; }

wait_for() {
  local what="$1" timeout="$2"
  shift 2
  local deadline=$((SECONDS + timeout))
  until "$@" >/dev/null 2>&1; do
    if ((SECONDS >= deadline)); then
      printf '  FAIL  %s: not within %ss\n' "$what" "$timeout"
      failed=$((failed + 1))
      return 1
    fi
    sleep 1
  done
}

healthy() { curl -fsS "$base/health" >/dev/null; }
job_state_is() { [[ "$(job "$1" state)" == "$2" ]]; }
host_state_is() { [[ "$(host "$1" state)" == "$2" ]]; }
server_logged() { grep -Eq "$1" < <(compose logs server 2>/dev/null); }
run_count() { api "/jobs/$1/runs" | python3 -c 'import json, sys; print(len(json.load(sys.stdin)["items"]))'; }

build_jobrun() {
  if [[ -n "${JOBRUN_BIN:-}" ]]; then
    jobrun="$JOBRUN_BIN"
  elif command -v go >/dev/null; then
    (cd "$repo" && go build -o "$tmp/jobrun" ./cmd/jobrun)
    jobrun="$tmp/jobrun"
  else
    docker run --rm -v "$repo:/src:ro" -v "$tmp:/out" -w /src -e CGO_ENABLED=0 \
      -e GOFLAGS=-buildvcs=false "$go_image" go build -o /out/jobrun ./cmd/jobrun
    jobrun="$tmp/jobrun"
  fi
}

prepare() {
  tmp="$(mktemp -d)"
  mkdir "$tmp/config"
  cat >"$tmp/config/jobs.yaml" <<JOBS
defaults: {start_grace: 5s}
jobs:
  - {id: e2e-ok, start_interval: 60s, max_duration: 5s}
  - {id: e2e-fail, start_interval: 60s, max_duration: 5s}
  - {id: e2e-slow, start_interval: 60s, max_duration: 3s}
  - {id: e2e-graced, start_interval: 60s, max_duration: 2s, finish_grace: 3s}
  - {id: e2e-timer, start_interval: 10s, max_duration: 5s, start_grace: 2s}
  - {id: e2e-offline, start_interval: 60s, max_duration: 5s}
hosts:
  - {name: e2e-agent, address: "host.docker.internal:$agent_port"}
  - {name: e2e-lost, address: "192.0.2.1:9105"}
JOBS
  agent_token="$(openssl rand -hex 32)"
  cat >"$tmp/env" <<ENV
POSTGRES_USER=wozniak
POSTGRES_PASSWORD=$(openssl rand -hex 16)
POSTGRES_DB=wozniak
WOZNIAK_TOKEN=$(openssl rand -hex 32)
WOZNIAK_AGENT_TOKEN=$agent_token
WOZNIAK_AGENT_POLL_INTERVAL=1s
ENV
  cat >"$tmp/override.yaml" <<OVERRIDE
services:
  server:
    ports:
      - "127.0.0.1:$port:8080"
    volumes:
      - $tmp/config:/etc/wozniak:ro
OVERRIDE
  export WOZNIAK_URL="http://127.0.0.1:$port"
  WOZNIAK_TOKEN="$(sed -n 's/^WOZNIAK_TOKEN=//p' "$tmp/env")"
  export WOZNIAK_TOKEN
}

start_agent() {
  WOZNIAK_AGENT_TOKEN="$agent_token" WOZNIAK_AGENT_LISTEN="0.0.0.0:$agent_port" \
    "$jobrun" agent 2>>"$tmp/agent.log" &
  agent_pid=$!
}

stop_agent() {
  if [[ -n "$agent_pid" ]]; then
    kill "$agent_pid" 2>/dev/null || true
    wait "$agent_pid" 2>/dev/null || true
    agent_pid=""
  fi
}

cleanup() {
  stop_agent
  if [[ -n "$tmp" ]]; then
    if [[ "${E2E_KEEP:-}" == 1 ]]; then
      # The containers mount this directory, and compose needs its env file.
      printf '\nkept %s with settings in %s\nremove: docker compose -p %s down -v && rm -rf %s\n' \
        "$project" "$tmp" "$project" "$tmp"
      return
    fi
    compose down -v --rmi local --remove-orphans >/dev/null 2>&1 || true
    rm -rf "$tmp"
  fi
}

scenario_success() {
  log "successful run -> succeeded"
  local code=0
  "$jobrun" e2e-ok -- sh -c 'echo working; sleep 1' || code=$?
  check "jobrun exit code" "$code" 0
  check "job state" "$(job e2e-ok state)" succeeded
  check "run status" "$(job e2e-ok last_run.status)" succeeded
  check "run late" "$(job e2e-ok last_run.late)" false
}

scenario_failure() {
  log "failing run -> failed"
  local code=0
  "$jobrun" e2e-fail -- sh -c 'echo "storage is unreachable" >&2; exit 3' 2>/dev/null || code=$?
  check "jobrun exit code" "$code" 3
  check "job state" "$(job e2e-fail state)" failed
  check "run exit_code" "$(job e2e-fail last_run.exit_code)" 3
  check "run message" "$(job e2e-fail last_run.message)" "command exited with code 3"
}

scenario_overrun() {
  log "run longer than max_duration -> finish_overdue, then late result"
  "$jobrun" e2e-slow -- sleep 6 &
  local pid=$!
  wait_for "e2e-slow finish_overdue" 6 job_state_is e2e-slow finish_overdue || true
  check "job state while running" "$(job e2e-slow state)" finish_overdue
  check "run late while running" "$(job e2e-slow last_run.late)" true
  check "run finished_at while running" "$(job e2e-slow last_run.finished_at)" null
  local code=0
  wait "$pid" || code=$?
  check "jobrun exit code" "$code" 0
  check "job state after finish" "$(job e2e-slow state)" succeeded
  check "run late after finish" "$(job e2e-slow last_run.late)" true
}

scenario_finish_grace() {
  log "run past max_duration but within finish_grace -> on time"
  check "finish_grace from the config" "$(job e2e-graced settings.finish_grace_seconds)" 3
  check "start_grace from defaults" "$(job e2e-graced settings.start_grace_seconds)" 5
  "$jobrun" e2e-graced -- sleep 3.5 &
  local pid=$!
  sleep 2.5
  check "job state past max_duration" "$(job e2e-graced state)" running
  check "run late past max_duration" "$(job e2e-graced last_run.late)" false
  local code=0
  wait "$pid" || code=$?
  check "jobrun exit code" "$code" 0
  check "job state after finish" "$(job e2e-graced state)" succeeded
  check "run late after finish" "$(job e2e-graced last_run.late)" false
}

scenario_timer_run() {
  log "job e2e-timer runs once, then its timer stops"
  "$jobrun" e2e-timer -- true
  check "job state" "$(job e2e-timer state)" succeeded
}

scenario_offline() {
  log "server stops during a run -> jobrun reports delivery error, keeps exit code"
  local errors="$tmp/offline.err" code=0
  WOZNIAK_FINISH_BUDGET=5s "$jobrun" e2e-offline -- sh -c 'sleep 4; exit 7' 2>"$errors" &
  local pid=$!
  wait_for "e2e-offline running" 3 job_state_is e2e-offline running || true
  compose stop server >/dev/null 2>&1
  wait "$pid" || code=$?
  check "jobrun exit code" "$code" 7
  if grep -q 'cannot report finish for "e2e-offline"' "$errors"; then
    check "delivery error in stderr" yes yes
  else
    check "delivery error in stderr" "$(tr '\n' ' ' <"$errors")" "cannot report finish"
  fi
  compose start server >/dev/null 2>&1
  wait_for "server back" 60 healthy || true
  check "run finished_at" "$(job e2e-offline last_run.finished_at)" null
  wait_for "e2e-offline finish_overdue" 10 job_state_is e2e-offline finish_overdue || true
  check "job state without finish" "$(job e2e-offline state)" finish_overdue
}

scenario_agent() {
  log "server polls the agent -> online, agent_down, unreachable"
  start_agent
  wait_for "e2e-agent online" 20 host_state_is e2e-agent online || true
  check "agent state" "$(host e2e-agent state)" online
  check "agent version" "$(host e2e-agent agent_version)" dev
  check "agent error" "$(host e2e-agent error)" null
  check "agent without token" "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$agent_port/healthz")" 401
  check "metrics without token" "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$agent_port/metrics")" 401
  local uptime
  uptime="$(api /hosts/e2e-agent/metrics | python3 -c '
import json, sys
print(any(p["metric"] == "uptime_seconds" and p["value"] >= 0 for p in json.load(sys.stdin)["latest"]))
')"
  check "agent uptime was stored" "$uptime" True
  stop_agent
  wait_for "e2e-agent agent_down" 20 host_state_is e2e-agent agent_down || true
  check "stopped agent state" "$(host e2e-agent state)" agent_down
  check "stopped agent error" "$(host e2e-agent error)" "connection refused"
  if [[ "$(host e2e-agent last_seen_at)" != null ]]; then
    check "stopped agent last_seen_at kept" yes yes
  else
    check "stopped agent last_seen_at kept" null "a time"
  fi
  wait_for "e2e-lost unreachable" 30 host_state_is e2e-lost unreachable || true
  check "lost machine state" "$(host e2e-lost state)" unreachable
  check "lost machine last_seen_at" "$(host e2e-lost last_seen_at)" null
  wait_for "server logs agent_down" 10 server_logged "host e2e-agent: online -> agent_down since" || true
  if server_logged "host e2e-agent: online -> agent_down since"; then
    check "server logged agent_down" yes yes
  fi
  start_agent
  wait_for "e2e-agent back online" 20 host_state_is e2e-agent online || true
  check "restarted agent state" "$(host e2e-agent state)" online
}

scenario_restart() {
  log "stack restart -> history kept, deadlines still checked"
  local ids=(e2e-ok e2e-fail e2e-slow e2e-graced e2e-timer e2e-offline) runs=() i before_runs before_since
  for i in "${!ids[@]}"; do
    runs[i]="$(job "${ids[i]}" last_run.run_id)"
  done
  before_runs="$(run_count e2e-ok)"
  before_since="$(job e2e-timer monitoring_since)"
  compose down >/dev/null 2>&1
  compose up -d db server >/dev/null 2>&1
  wait_for "server back" 90 healthy || true
  for i in "${!ids[@]}"; do
    check "${ids[i]} last run" "$(job "${ids[i]}" last_run.run_id)" "${runs[i]}"
  done
  check "e2e-ok runs" "$(run_count e2e-ok)" "$before_runs"
  check "e2e-timer monitoring_since" "$(job e2e-timer monitoring_since)" "$before_since"
  check "e2e-fail state" "$(job e2e-fail state)" failed
  check "e2e-lost state kept" "$(host e2e-lost state)" unreachable
}

scenario_timer_stopped() {
  log "no start within start_interval + start_grace -> start_overdue"
  wait_for "e2e-timer start_overdue" 30 job_state_is e2e-timer start_overdue || true
  check "job state" "$(job e2e-timer state)" start_overdue
  check "state_since" "$(job e2e-timer state_since)" "$(job e2e-timer next_start_due_at)"
  wait_for "checker logs e2e-timer" 30 server_logged "job e2e-timer: (succeeded -> )?start_overdue since" || true
  if server_logged "job e2e-timer: (succeeded -> )?start_overdue since"; then
    check "checker logged start_overdue" yes yes
  fi
}

main() {
  if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
    usage
    return
  fi
  local tool
  for tool in docker curl python3 openssl; do
    command -v "$tool" >/dev/null || { echo "e2e: $tool is required" >&2; exit 1; }
  done
  trap cleanup EXIT
  prepare
  build_jobrun
  log "starting $project on 127.0.0.1:$port"
  # A kept stack has a database with another password.
  compose down -v --remove-orphans >/dev/null 2>&1 || true
  if ! compose up -d --build --wait db server >"$tmp/compose.log" 2>&1; then
    cat "$tmp/compose.log" >&2
    exit 1
  fi
  if ! wait_for "server healthy" 90 healthy; then
    compose logs server >&2 || true
    exit 1
  fi

  scenario_success
  scenario_failure
  scenario_overrun
  scenario_finish_grace
  scenario_timer_run
  scenario_offline
  scenario_agent
  scenario_restart
  scenario_timer_stopped

  printf '\n%d passed, %d failed\n' "$passed" "$failed"
  ((failed == 0))
}

main "$@"
