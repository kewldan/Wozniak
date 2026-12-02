-- name: InsertEvent :one
INSERT INTO events (received_at, run_id, job_id, type, duplicate, payload)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpsertRunStart :one
INSERT INTO runs (
  run_id, job_id, first_seen_at,
  start_received_at, start_occurred_at, start_host, start_message
) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (run_id) DO UPDATE SET
  start_received_at = COALESCE(runs.start_received_at, excluded.start_received_at),
  start_occurred_at = COALESCE(runs.start_occurred_at, excluded.start_occurred_at),
  start_host = COALESCE(runs.start_host, excluded.start_host),
  start_message = COALESCE(runs.start_message, excluded.start_message)
RETURNING *;

-- name: UpsertRunFinish :one
INSERT INTO runs (
  run_id, job_id, first_seen_at,
  finish_received_at, finish_occurred_at, finish_host, finish_message,
  exit_code, reported_duration_ms
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (run_id) DO UPDATE SET
  finish_received_at = COALESCE(runs.finish_received_at, excluded.finish_received_at),
  finish_occurred_at = COALESCE(runs.finish_occurred_at, excluded.finish_occurred_at),
  finish_host = COALESCE(runs.finish_host, excluded.finish_host),
  finish_message = COALESCE(runs.finish_message, excluded.finish_message),
  exit_code = COALESCE(runs.exit_code, excluded.exit_code),
  reported_duration_ms = COALESCE(runs.reported_duration_ms, excluded.reported_duration_ms)
RETURNING *;