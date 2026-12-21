#!/usr/bin/env bash
set -euo pipefail

base="${1:-origin/main}"
readonly dir="db/migrations"
failed=0

if ! git rev-parse --verify --quiet "$base^{commit}" >/dev/null; then
  printf 'migration check: %s is not a known commit; fetch the base branch first\n' "$base" >&2
  exit 1
fi

label() {
  case "$1" in
    M) printf 'modified' ;;
    D) printf 'deleted' ;;
    T) printf 'replaced by a different file type' ;;
    *) printf '%s' "$1" ;;
  esac
}

while IFS=$'\t' read -r status path rest; do
  [[ -z "${path:-}" ]] && continue
  [[ "$path" == *.sql ]] || continue
  case "$status" in
    A) ;;
    *)
      printf 'migration check: %s was %s; migrations already merged into %s must not be changed\n' \
        "$path" "$(label "$status")" "$base" >&2
      printf '               add a new numbered migration instead of editing an existing one\n' >&2
      failed=1
      ;;
  esac
done < <(git diff --name-status --no-renames "$base"...HEAD -- "$dir")

max=0
while IFS= read -r path; do
  name="${path##*/}"
  if [[ "$name" =~ ^([0-9]+)_.*\.sql$ ]]; then
    n=$((10#${BASH_REMATCH[1]}))
    if (( n > max )); then
      max=$n
    fi
  fi
done < <(git ls-tree --name-only "$base" "$dir/")

expected=$((max + 1))

while IFS= read -r path; do
  name="${path##*/}"
  if [[ ! "$name" =~ ^([0-9]+)_.*\.sql$ ]]; then
    printf 'migration check: %s must be named <number>_<name>.sql\n' "$path" >&2
    failed=1
    continue
  fi

  n=$((10#${BASH_REMATCH[1]}))
  if (( n != expected )); then
    printf 'migration check: %s has number %05d, expected %05d (the next number after %05d in %s)\n' \
      "$path" "$n" "$expected" "$max" "$base" >&2
    failed=1
  fi
  expected=$((expected + 1))
done < <(git diff --name-only --diff-filter=A --no-renames "$base"...HEAD -- "$dir" | grep '\.sql$' | sort || true)

if (( failed != 0 )); then
  exit 1
fi

printf 'migration check: ok\n'