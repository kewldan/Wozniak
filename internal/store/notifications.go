package store

import (
	"context"
	"time"

	"github.com/kewldan/Wozniak/internal/monitor"
)

// ObserveNotifications records significant transitions and queues them atomically.
// A pending or running job has not demonstrated recovery.
func (q *Queries) ObserveNotifications(ctx context.Context, at time.Time, statuses []JobStatus) error {
	ids := make([]string, 0, len(statuses))
	states := make([]string, 0, len(statuses))
	for _, status := range statuses {
		ids = append(ids, status.Job.ID)
		states = append(states, string(status.State.State))
	}
	_, err := q.db.Exec(ctx, `
WITH observed AS (
  SELECT job_id, status,
         CASE WHEN status IN ('failed', 'start_overdue', 'finish_overdue') THEN status END AS problem
  FROM unnest($1::text[], $2::text[]) AS o(job_id, status)
), changes AS (
  INSERT INTO job_notification_state AS s (job_id, problem, observed_at)
  SELECT job_id, problem, $3 FROM observed ORDER BY job_id
  ON CONFLICT (job_id) DO UPDATE SET
    problem = CASE WHEN (SELECT status FROM observed WHERE job_id = excluded.job_id) IN ('pending', 'running')
                   THEN s.problem ELSE excluded.problem END,
    observed_at = excluded.observed_at
  WHERE s.observed_at < excluded.observed_at
  RETURNING WITH (OLD AS previous, NEW AS current)
    current.job_id, current.problem, previous.problem AS previous_problem
)
INSERT INTO telegram_outbox (job_id, status)
SELECT job_id, COALESCE(problem, 'succeeded')
FROM changes WHERE problem IS DISTINCT FROM previous_problem
ORDER BY job_id`, ids, states, at)
	return err
}

type Notification struct {
	ID     int64
	JobID  string
	Status monitor.Status
}

// PeekNotification leaves the message pending while the HTTP request is prepared.
func (q *Queries) PeekNotification(ctx context.Context) (Notification, error) {
	var n Notification
	err := q.db.QueryRow(ctx, `
SELECT id, job_id, status FROM (
  SELECT id, job_id, status, ready_at
  FROM telegram_outbox WHERE dispatch_started_at IS NULL
  ORDER BY id LIMIT 1
) AS next WHERE ready_at <= now()`).Scan(&n.ID, &n.JobID, &n.Status)
	return n, err
}

// BeginNotification records the dispatch boundary and lets only one worker
// send the request. An attempt with an unknown outcome is not sent again.
func (q *Queries) BeginNotification(ctx context.Context, id int64) (bool, error) {
	tag, err := q.db.Exec(ctx, `
UPDATE telegram_outbox SET dispatch_started_at = now()
WHERE id = $1 AND dispatch_started_at IS NULL AND ready_at <= now()`, id)
	return tag.RowsAffected() == 1, err
}

func (q *Queries) FinishNotification(ctx context.Context, id int64) error {
	_, err := q.db.Exec(ctx, `DELETE FROM telegram_outbox WHERE id = $1 AND dispatch_started_at IS NOT NULL`, id)
	return err
}

func (q *Queries) RetryNotification(ctx context.Context, id int64, delay time.Duration) error {
	_, err := q.db.Exec(ctx, `
UPDATE telegram_outbox SET ready_at = now() + $2 * INTERVAL '1 second', dispatch_started_at = NULL
WHERE id = $1 AND dispatch_started_at IS NOT NULL`, id, delay.Seconds())
	return err
}

// PruneNotifications removes old attempts, leaving unsent and rate-limited
// notifications alone because they have no dispatch timestamp.
func (q *Queries) PruneNotifications(ctx context.Context, before time.Time) error {
	_, err := q.db.Exec(ctx, `DELETE FROM telegram_outbox WHERE dispatch_started_at < $1`, before)
	return err
}
