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

// TakeNotification consumes the next message before sending it. Telegram has
// no deduplication key, so an ambiguous send must not be repeated on restart.
func (q *Queries) TakeNotification(ctx context.Context) (Notification, error) {
	var n Notification
	err := q.db.QueryRow(ctx, `
DELETE FROM telegram_outbox
WHERE id = (SELECT id FROM telegram_outbox ORDER BY id LIMIT 1 FOR UPDATE)
  AND ready_at <= now()
RETURNING id, job_id, status`).Scan(&n.ID, &n.JobID, &n.Status)
	return n, err
}

func (q *Queries) RetryNotification(ctx context.Context, n Notification, delay time.Duration) error {
	_, err := q.db.Exec(ctx, `
INSERT INTO telegram_outbox (id, job_id, status, ready_at)
VALUES ($1, $2, $3, now() + $4 * INTERVAL '1 second')`, n.ID, n.JobID, string(n.Status), delay.Seconds())
	return err
}
