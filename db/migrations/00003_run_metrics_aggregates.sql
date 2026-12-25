-- +goose NO TRANSACTION
-- +goose Up
CREATE MATERIALIZED VIEW IF NOT EXISTS run_samples_hourly
WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT
  time_bucket(INTERVAL '1 hour', at) AS bucket,
  job_id,
  sum(cpu_percent) AS cpu_percent_sum,
  count(*) AS samples,
  max(rss_bytes) AS max_rss_bytes
FROM run_samples
GROUP BY bucket, job_id
WITH NO DATA;

CREATE MATERIALIZED VIEW IF NOT EXISTS run_samples_daily
WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT
  time_bucket(INTERVAL '1 day', bucket) AS bucket,
  job_id,
  sum(cpu_percent_sum) AS cpu_percent_sum,
  sum(samples) AS samples,
  max(max_rss_bytes) AS max_rss_bytes
FROM run_samples_hourly
GROUP BY time_bucket(INTERVAL '1 day', bucket), job_id
WITH NO DATA;

SELECT add_continuous_aggregate_policy('run_samples_hourly',
  start_offset => INTERVAL '7 days',
  end_offset => INTERVAL '1 hour',
  schedule_interval => INTERVAL '30 minutes',
  if_not_exists => true);

SELECT add_continuous_aggregate_policy('run_samples_daily',
  start_offset => INTERVAL '60 days',
  end_offset => INTERVAL '1 day',
  schedule_interval => INTERVAL '1 hour',
  if_not_exists => true);

SELECT add_retention_policy('run_samples', drop_after => INTERVAL '30 days', if_not_exists => true);
SELECT add_retention_policy('run_samples_hourly', drop_after => INTERVAL '180 days', if_not_exists => true);

-- +goose Down
DROP MATERIALIZED VIEW IF EXISTS run_samples_daily;
DROP MATERIALIZED VIEW IF EXISTS run_samples_hourly;
SELECT remove_retention_policy('run_samples', if_exists => true);
