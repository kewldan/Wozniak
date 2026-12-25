-- name: UpsertJob :exec
-- A job that comes back after removal starts monitoring over.
INSERT INTO jobs (
  id, name, start_interval_seconds, max_duration_seconds,
  start_grace_seconds, finish_grace_seconds, monitoring_since
) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) DO UPDATE SET
  name = excluded.name,
  start_interval_seconds = excluded.start_interval_seconds,
  max_duration_seconds = excluded.max_duration_seconds,
  start_grace_seconds = excluded.start_grace_seconds,
  finish_grace_seconds = excluded.finish_grace_seconds,
  monitoring_since = CASE
    WHEN jobs.removed_at IS NULL THEN jobs.monitoring_since
    ELSE excluded.monitoring_since
  END,
  removed_at = NULL;

-- name: RemoveJobsExcept :execrows
UPDATE jobs SET removed_at = sqlc.arg(removed_at)
WHERE removed_at IS NULL AND NOT (id = ANY (sqlc.arg(keep_ids)::text[]));

-- name: ListJobs :many
SELECT * FROM jobs WHERE removed_at IS NULL ORDER BY id;

-- name: GetJob :one
SELECT * FROM jobs WHERE id = $1 AND removed_at IS NULL;

-- name: GetJobForNotification :one
SELECT * FROM jobs WHERE id = $1 AND removed_at IS NULL FOR NO KEY UPDATE;

-- name: WeeklySuccessRates :many
SELECT job_id, (100.0 * count(*) FILTER (WHERE exit_code = 0) / count(*))::double precision AS percent
FROM runs
WHERE finish_received_at >= sqlc.arg(range_from)::timestamptz
  AND finish_received_at < sqlc.arg(range_to)::timestamptz
GROUP BY job_id;

-- name: JobWeeklySuccessRate :many
-- No row when the job has no finished runs in the range.
SELECT (100.0 * count(*) FILTER (WHERE exit_code = 0) / count(*))::double precision AS percent
FROM runs
WHERE job_id = sqlc.arg(job_id)
  AND finish_received_at >= sqlc.arg(range_from)::timestamptz
  AND finish_received_at < sqlc.arg(range_to)::timestamptz
HAVING count(*) > 0;
