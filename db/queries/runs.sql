-- name: GetRun :one
SELECT * FROM runs WHERE run_id = $1;

-- name: ListRunsNewestFirst :many
-- Pass the last row as the cursor. The coalesced bounds keep the keyset condition usable as an
-- index condition in generic plans too. The filters repeat monitor.EvaluateRun.
SELECT runs.* FROM runs JOIN jobs ON jobs.id = runs.job_id
CROSS JOIN LATERAL (SELECT
  runs.start_received_at + make_interval(secs =>
    jobs.max_duration_seconds::double precision + jobs.finish_grace_seconds::double precision)
  < sqlc.arg(now)::timestamptz AS yes) AS overdue
WHERE runs.job_id = sqlc.arg(job_id)
  AND (runs.first_seen_at, runs.run_id) < (
    coalesce(sqlc.narg(before_seen_at)::timestamptz, 'infinity'::timestamptz),
    coalesce(sqlc.narg(before_run_id)::uuid, 'ffffffff-ffff-ffff-ffff-ffffffffffff'::uuid))
  AND (sqlc.narg(status)::text IS NULL OR sqlc.narg(status)::text = CASE
    WHEN runs.finish_received_at IS NOT NULL AND runs.exit_code = 0 THEN 'succeeded'
    WHEN runs.finish_received_at IS NOT NULL THEN 'failed'
    WHEN overdue.yes THEN 'finish_overdue'
    ELSE 'running' END)
  AND (sqlc.narg(late)::boolean IS NULL OR sqlc.narg(late)::boolean = CASE
    WHEN runs.finish_received_at IS NOT NULL THEN runs.late
    ELSE overdue.yes END)
ORDER BY runs.first_seen_at DESC, runs.run_id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListRunsOldestFirst :many
-- Pass the last row as the cursor. The coalesced bounds keep the keyset condition usable as an
-- index condition in generic plans too. The filters repeat monitor.EvaluateRun.
SELECT runs.* FROM runs JOIN jobs ON jobs.id = runs.job_id
CROSS JOIN LATERAL (SELECT
  runs.start_received_at + make_interval(secs =>
    jobs.max_duration_seconds::double precision + jobs.finish_grace_seconds::double precision)
  < sqlc.arg(now)::timestamptz AS yes) AS overdue
WHERE runs.job_id = sqlc.arg(job_id)
  AND (runs.first_seen_at, runs.run_id) > (
    coalesce(sqlc.narg(before_seen_at)::timestamptz, '-infinity'::timestamptz),
    coalesce(sqlc.narg(before_run_id)::uuid, '00000000-0000-0000-0000-000000000000'::uuid))
  AND (sqlc.narg(status)::text IS NULL OR sqlc.narg(status)::text = CASE
    WHEN runs.finish_received_at IS NOT NULL AND runs.exit_code = 0 THEN 'succeeded'
    WHEN runs.finish_received_at IS NOT NULL THEN 'failed'
    WHEN overdue.yes THEN 'finish_overdue'
    ELSE 'running' END)
  AND (sqlc.narg(late)::boolean IS NULL OR sqlc.narg(late)::boolean = CASE
    WHEN runs.finish_received_at IS NOT NULL THEN runs.late
    ELSE overdue.yes END)
ORDER BY runs.first_seen_at ASC, runs.run_id ASC
LIMIT sqlc.arg(row_limit);

-- name: GetActiveRun :one
-- Runs of removed jobs are hidden.
SELECT runs.* FROM runs JOIN jobs ON jobs.id = runs.job_id
WHERE runs.run_id = $1 AND jobs.removed_at IS NULL;

-- name: ListStateRuns :many
-- For every job: the run seen last and the run active last, one index probe each.
SELECT * FROM runs WHERE run_id IN (
  SELECT (SELECT seen.run_id FROM runs AS seen WHERE seen.job_id = jobs.id
    ORDER BY seen.first_seen_at DESC, seen.run_id DESC LIMIT 1)
  FROM jobs WHERE jobs.removed_at IS NULL
  UNION
  SELECT (SELECT active.run_id FROM runs AS active WHERE active.job_id = jobs.id
    ORDER BY coalesce(active.start_received_at, active.finish_received_at) DESC, active.run_id DESC LIMIT 1)
  FROM jobs WHERE jobs.removed_at IS NULL
)
ORDER BY job_id, first_seen_at, run_id;

-- name: ListStateRunsForJob :many
SELECT * FROM (
  (SELECT * FROM runs WHERE runs.job_id = $1 ORDER BY first_seen_at DESC, run_id DESC LIMIT 1)
  UNION
  (SELECT * FROM runs WHERE runs.job_id = $1
    ORDER BY coalesce(start_received_at, finish_received_at) DESC, run_id DESC LIMIT 1)
) AS state_runs;
