-- name: UpsertJob :exec
INSERT INTO jobs (name, schedule, timeout_seconds)
VALUES ($1, $2, $3)
ON CONFLICT (name) DO UPDATE
SET schedule        = EXCLUDED.schedule,
    timeout_seconds = EXCLUDED.timeout_seconds,
    active          = true,
    updated_at      = now();

-- name: DeactivateJobsNotIn :exec
UPDATE jobs
SET active = false, updated_at = now()
WHERE active AND name <> ALL(sqlc.arg(names)::text[]);