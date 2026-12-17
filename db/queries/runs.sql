-- name: GetRun :one
SELECT * FROM runs WHERE run_id = $1;

-- name: ListRunsByJob :many
-- Newest first. Pass the last row's first_seen_at and run_id as the cursor.
SELECT * FROM runs
WHERE job_id = sqlc.arg(job_id)
  AND (sqlc.narg(before_seen_at)::timestamptz IS NULL
    OR (first_seen_at, run_id)
      < (sqlc.narg(before_seen_at)::timestamptz, sqlc.narg(before_run_id)::uuid))
ORDER BY first_seen_at DESC, run_id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListLatestRuns :many
SELECT DISTINCT ON (job_id) * FROM runs
ORDER BY job_id, first_seen_at DESC, run_id DESC;

-- name: ListStateRuns :many
SELECT * FROM (
  (SELECT DISTINCT ON (job_id) * FROM runs
    ORDER BY job_id, first_seen_at DESC, run_id DESC)
  UNION
  (SELECT DISTINCT ON (job_id) * FROM runs
    ORDER BY job_id,
      coalesce(start_received_at, finish_received_at) DESC, run_id DESC)
) AS state_runs
ORDER BY job_id, first_seen_at, run_id;

-- name: ListStateRunsForJob :many
SELECT * FROM (
  (SELECT * FROM runs WHERE runs.job_id = $1 ORDER BY first_seen_at DESC, run_id DESC LIMIT 1)
  UNION
  (SELECT * FROM runs WHERE runs.job_id = $1
    ORDER BY coalesce(start_received_at, finish_received_at) DESC, run_id DESC LIMIT 1)
) AS state_runs;
