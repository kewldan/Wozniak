-- +goose Up
CREATE INDEX runs_job_id_activity_idx
  ON runs (job_id, (coalesce(start_received_at, finish_received_at)) DESC, run_id DESC);

-- +goose Down
DROP INDEX runs_job_id_activity_idx;
