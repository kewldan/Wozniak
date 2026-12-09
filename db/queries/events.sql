-- name: InsertEvent :one
INSERT INTO events (received_at, run_id, job_id, type, duplicate, payload)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: LockRun :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(run_id)::uuid::text, 0));

-- name: GetRunForUpdate :one
SELECT * FROM runs WHERE run_id = $1 FOR UPDATE;

-- name: InsertRun :one
INSERT INTO runs (
  run_id, job_id, first_seen_at,
  start_received_at, start_occurred_at, start_host, start_message,
  finish_received_at, finish_occurred_at, finish_host, finish_message,
  exit_code, reported_duration_ms, late
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: UpdateRun :one
UPDATE runs SET
  start_received_at = $2,
  start_occurred_at = $3,
  start_host = $4,
  start_message = $5,
  finish_received_at = $6,
  finish_occurred_at = $7,
  finish_host = $8,
  finish_message = $9,
  exit_code = $10,
  reported_duration_ms = $11,
  late = $12
WHERE run_id = $1
RETURNING *;