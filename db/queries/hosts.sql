-- name: UpsertHost :exec
INSERT INTO hosts (name, state, state_since)
VALUES (sqlc.arg(name), 'unknown', sqlc.arg(now))
ON CONFLICT (name) DO UPDATE SET
  state = CASE WHEN hosts.removed_at IS NULL THEN hosts.state ELSE 'unknown' END,
  state_since = CASE WHEN hosts.removed_at IS NULL THEN hosts.state_since ELSE excluded.state_since END,
  last_error = CASE WHEN hosts.removed_at IS NULL THEN hosts.last_error ELSE NULL END,
  removed_at = NULL;

-- name: RemoveHostsExcept :execrows
UPDATE hosts SET removed_at = sqlc.arg(removed_at)
WHERE removed_at IS NULL AND NOT (name = ANY (sqlc.arg(keep_names)::text[]));

-- name: ListHosts :many
SELECT * FROM hosts WHERE removed_at IS NULL ORDER BY name;

-- name: GetActiveHost :one
SELECT * FROM hosts WHERE name = $1 AND removed_at IS NULL;

-- name: RecordHostCheck :exec
UPDATE hosts SET
  state = sqlc.arg(state),
  state_since = sqlc.arg(state_since),
  last_checked_at = sqlc.arg(checked_at),
  last_seen_at = coalesce(sqlc.narg(seen_at), last_seen_at),
  agent_version = coalesce(sqlc.narg(agent_version), agent_version),
  agent_started_at = coalesce(sqlc.narg(agent_started_at), agent_started_at),
  last_error = sqlc.narg(last_error)
WHERE name = sqlc.arg(name) AND removed_at IS NULL;
