-- name: ListNotificationStates :many
SELECT * FROM job_notification_state;

-- name: GetNotificationState :one
SELECT * FROM job_notification_state WHERE job_id = $1;

-- name: SaveNotificationState :exec
INSERT INTO job_notification_state (job_id, problem, problem_since, observed_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (job_id) DO UPDATE SET
  problem = excluded.problem,
  problem_since = excluded.problem_since,
  observed_at = excluded.observed_at;

-- name: QueueNotification :exec
INSERT INTO telegram_outbox (job_id, status, since, run_id, exit_code)
VALUES ($1, $2, $3, $4, $5);

-- name: ForgetRemovedJobStates :exec
DELETE FROM job_notification_state
WHERE job_id IN (SELECT id FROM jobs WHERE removed_at IS NOT NULL);

-- name: ForgetRemovedJobMessages :exec
DELETE FROM telegram_outbox
WHERE dispatch_started_at IS NULL
  AND job_id IN (SELECT id FROM jobs WHERE removed_at IS NOT NULL);

-- name: PeekOutbox :one
-- The oldest waiting message holds back the rest, which keeps their order.
SELECT o.*, j.name AS job_name FROM (
  SELECT * FROM telegram_outbox WHERE dispatch_started_at IS NULL ORDER BY id LIMIT 1
) AS o JOIN jobs j ON j.id = o.job_id
WHERE o.ready_at <= now();

-- name: BeginOutbox :execrows
UPDATE telegram_outbox SET dispatch_started_at = now()
WHERE id = $1 AND dispatch_started_at IS NULL AND ready_at <= now();

-- name: FinishOutbox :exec
DELETE FROM telegram_outbox WHERE id = $1 AND dispatch_started_at IS NOT NULL;

-- name: RequeueOutbox :exec
UPDATE telegram_outbox SET
  ready_at = now() + make_interval(secs => sqlc.arg(delay_seconds)::double precision),
  dispatch_started_at = NULL,
  unsent_attempts = sqlc.arg(unsent_attempts),
  unconfirmed_attempts = sqlc.arg(unconfirmed_attempts)
WHERE id = sqlc.arg(id) AND dispatch_started_at IS NOT NULL;

-- name: PruneOutbox :exec
DELETE FROM telegram_outbox WHERE dispatch_started_at < sqlc.arg(before)::timestamptz;
