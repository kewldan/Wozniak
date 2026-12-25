#!/usr/bin/env bash
# Tests how deploy/install.sh writes jobrun.env. Needs no root and no systemd.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=deploy/install.sh
source "$repo_root/deploy/install.sh"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
env_path="$work/jobrun.env"
failed=0

check() {
  if [[ "$2" == "$3" ]]; then
    printf '  ok    %s\n' "$1"
  else
    printf '  FAIL  %s\n--- got\n%s\n--- want\n%s\n' "$1" "$2" "$3"
    failed=1
  fi
}

# apply NAME=VALUE... runs write_env with only these settings, in a subshell.
apply() (
  unset "${env_keys[@]}"
  for setting in "$@"; do
    printf -v "${setting%%=*}" '%s' "${setting#*=}"
  done
  write_env "$env_path"
)

mode() { python3 -c 'import os, sys; print(oct(os.stat(sys.argv[1]).st_mode & 0o777))' "$1"; }

echo "== first install"
if apply WOZNIAK_URL=http://localhost:8080 >/dev/null 2>&1; then
  check "a URL without a token is refused" accepted refused
fi
check "nothing is written on refusal" "$(ls -A "$work")" ""
apply WOZNIAK_URL=http://localhost:8080 WOZNIAK_TOKEN=first-token >/dev/null
check "mode" "$(mode "$env_path")" 0o600
check "values" "$(grep -E '^WOZNIAK_(URL|TOKEN)=' "$env_path")" $'WOZNIAK_URL=http://localhost:8080\nWOZNIAK_TOKEN=first-token'
check "comments of the example" "$(grep -c '^# Optional delivery settings' "$env_path")" 1

echo "== rerun"
cat >"$env_path" <<'ENV'
# my notes
WOZNIAK_URL=http://old
WOZNIAK_TOKEN=old-token

WOZNIAK_AGENT_TOKEN=agent-token
# raised for the slow link
WOZNIAK_FINISH_BUDGET=5m
CUSTOM="kept as is"
WOZNIAK_TOKEN=repeated
# WOZNIAK_RETRY_BACKOFF=500ms
ENV
printf 'LAST=no-newline' >>"$env_path"
chmod 0644 "$env_path"
apply WOZNIAK_URL=http://new WOZNIAK_TOKEN='new&token\1' WOZNIAK_RETRY_BACKOFF=1s >/dev/null
check "only passed names change" "$(cat "$env_path")" '# my notes
WOZNIAK_URL=http://new
WOZNIAK_TOKEN="new&token\\1"

WOZNIAK_AGENT_TOKEN=agent-token
# raised for the slow link
WOZNIAK_FINISH_BUDGET=5m
CUSTOM="kept as is"
# WOZNIAK_RETRY_BACKOFF=500ms
LAST=no-newline
WOZNIAK_RETRY_BACKOFF=1s'
check "mode is tightened" "$(mode "$env_path")" 0o600
check "no temporary files" "$(ls -A "$work")" jobrun.env

before="$(cat "$env_path")"
apply >/dev/null
check "no settings: the file stays" "$(cat "$env_path")" "$before"
apply WOZNIAK_TOKEN=rotated >/dev/null
check "one setting is enough for an existing file" "$(env_value "$env_path" WOZNIAK_TOKEN)" rotated
for bad in 'WOZNIAK_AGENT_DISKS=/a'$'\n''X=1' 'WOZNIAK_TOKEN=change-me-please'; do
  before="$(cat "$env_path")"
  if apply "$bad" >/dev/null 2>&1; then
    check "bad value is refused" accepted refused
  fi
  check "a refused value changes nothing" "$(cat "$env_path")" "$before"
done

echo "== quoting"
# shellcheck disable=SC2016 # the value must stay unexpanded
tricky='/mnt/my disk,/mnt/$HOME"`x`\y'
apply "WOZNIAK_AGENT_DISKS=$tricky" >/dev/null
# shellcheck disable=SC1090
check "sh reads the value back" "$(set -a; . "$env_path"; printf '%s' "$WOZNIAK_AGENT_DISKS")" "$tricky"

echo "== --env-file"
cat >"$work/dotenv" <<'ENV'
POSTGRES_PASSWORD=private
WOZNIAK_TOKEN="from-file"
WOZNIAK_URL=http://from-file
WOZNIAK_AGENT_TOKEN=
ENV
got="$(
  unset "${env_keys[@]}"
  WOZNIAK_URL=http://from-environment
  load_settings "$work/dotenv"
  echo "$WOZNIAK_URL $WOZNIAK_TOKEN ${WOZNIAK_AGENT_TOKEN:-none} ${POSTGRES_PASSWORD:-none}"
)"
check "known names only, the environment wins" "$got" "http://from-environment from-file none none"

exit "$failed"
