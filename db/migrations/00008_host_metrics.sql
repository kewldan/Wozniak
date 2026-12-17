-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS host_samples (
  at timestamptz NOT NULL,
  host_name text NOT NULL REFERENCES hosts (name),
  metric text NOT NULL CHECK (metric IN (
    'uptime_seconds', 'load1', 'load5', 'load15', 'memory_total_bytes',
    'memory_available_bytes', 'disk_total_bytes', 'disk_available_bytes'
  )),
  mount text NOT NULL DEFAULT '',
  value double precision NOT NULL CHECK (value >= 0 AND value < 'Infinity'::double precision),
  PRIMARY KEY (host_name, at, metric, mount)
);

SELECT create_hypertable('host_samples', by_range('at', INTERVAL '1 day'), if_not_exists => true);

CREATE MATERIALIZED VIEW IF NOT EXISTS host_samples_hourly
WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT time_bucket(INTERVAL '1 hour', at) AS bucket, host_name, metric, mount, avg(value) AS value
FROM host_samples
GROUP BY bucket, host_name, metric, mount
WITH NO DATA;

CREATE MATERIALIZED VIEW IF NOT EXISTS host_samples_daily
WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT time_bucket(INTERVAL '1 day', at) AS bucket, host_name, metric, mount, avg(value) AS value
FROM host_samples
GROUP BY bucket, host_name, metric, mount
WITH NO DATA;

SELECT add_continuous_aggregate_policy('host_samples_hourly', start_offset => INTERVAL '7 days',
  end_offset => INTERVAL '1 hour', schedule_interval => INTERVAL '30 minutes',
  initial_start => now() + INTERVAL '30 minutes', if_not_exists => true);
SELECT add_continuous_aggregate_policy('host_samples_daily', start_offset => INTERVAL '7 days',
  end_offset => INTERVAL '1 day', schedule_interval => INTERVAL '1 hour',
  initial_start => now() + INTERVAL '1 hour', if_not_exists => true);

SELECT add_retention_policy('host_samples', drop_after => INTERVAL '30 days',
  initial_start => now() + INTERVAL '1 day', if_not_exists => true);
SELECT add_retention_policy('host_samples_hourly', drop_after => INTERVAL '180 days',
  initial_start => now() + INTERVAL '1 day', if_not_exists => true);
SELECT add_retention_policy('host_samples_daily', drop_after => INTERVAL '180 days',
  initial_start => now() + INTERVAL '1 day', if_not_exists => true);

-- +goose Down
SELECT remove_continuous_aggregate_policy(to_regclass(name), if_not_exists => true)
FROM (VALUES ('host_samples_daily'), ('host_samples_hourly')) AS views(name)
WHERE to_regclass(name) IS NOT NULL;

SELECT remove_retention_policy(to_regclass(name), if_exists => true)
FROM (VALUES ('host_samples_daily'), ('host_samples_hourly'), ('host_samples')) AS relations(name)
WHERE to_regclass(name) IS NOT NULL;

DROP MATERIALIZED VIEW IF EXISTS host_samples_daily;
DROP MATERIALIZED VIEW IF EXISTS host_samples_hourly;
DROP TABLE IF EXISTS host_samples;
