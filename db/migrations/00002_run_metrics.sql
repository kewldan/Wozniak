-- +goose Up
CREATE TABLE run_resources (
  run_id             uuid PRIMARY KEY REFERENCES runs (run_id),
  job_id             text NOT NULL REFERENCES jobs (id),
  cpu_time_ms        bigint NOT NULL CHECK (cpu_time_ms >= 0),
  peak_rss_bytes     bigint NOT NULL CHECK (peak_rss_bytes >= 0),
  sample_interval_ms integer NOT NULL CHECK (sample_interval_ms > 0)
);

CREATE TABLE run_samples (
  at          timestamptz NOT NULL,
  run_id      uuid NOT NULL,
  job_id      text NOT NULL,
  offset_ms   bigint NOT NULL CHECK (offset_ms >= 0),
  cpu_time_ms bigint NOT NULL CHECK (cpu_time_ms >= 0),
  cpu_percent double precision NOT NULL CHECK (cpu_percent >= 0),
  rss_bytes   bigint NOT NULL CHECK (rss_bytes >= 0)
);

SELECT create_hypertable('run_samples', by_range('at', INTERVAL '1 day'));

CREATE INDEX run_samples_run_id_idx ON run_samples (run_id, at);
CREATE INDEX run_samples_job_id_at_idx ON run_samples (job_id, at DESC);

CREATE INDEX runs_job_id_finish_received_at_idx
  ON runs (job_id, finish_received_at)
  WHERE finish_received_at IS NOT NULL;

-- +goose Down
DROP INDEX runs_job_id_finish_received_at_idx;
DROP TABLE run_samples;
DROP TABLE run_resources;
