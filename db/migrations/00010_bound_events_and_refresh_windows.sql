-- +goose Up
-- events is a raw log that nothing reads by run. Duplicates are recognised
-- through runs, so dropping old events does not affect them.
DROP INDEX events_run_id_idx;
SELECT add_retention_policy('events', drop_after => INTERVAL '90 days', if_not_exists => true);

-- A refresh window of 7 days lost aggregates after a longer outage. Raw
-- samples live for 30 days; two days of margin keep the window clear of
-- chunks that retention has dropped.
SELECT remove_continuous_aggregate_policy('run_samples_hourly', if_not_exists => true);
SELECT add_continuous_aggregate_policy('run_samples_hourly',
  start_offset => INTERVAL '28 days', end_offset => INTERVAL '1 hour',
  schedule_interval => INTERVAL '30 minutes', initial_start => now() + INTERVAL '30 minutes');
SELECT remove_continuous_aggregate_policy('host_samples_hourly', if_not_exists => true);
SELECT add_continuous_aggregate_policy('host_samples_hourly',
  start_offset => INTERVAL '28 days', end_offset => INTERVAL '1 hour',
  schedule_interval => INTERVAL '30 minutes', initial_start => now() + INTERVAL '30 minutes');
SELECT remove_continuous_aggregate_policy('host_samples_daily', if_not_exists => true);
SELECT add_continuous_aggregate_policy('host_samples_daily',
  start_offset => INTERVAL '28 days', end_offset => INTERVAL '1 day',
  schedule_interval => INTERVAL '1 hour', initial_start => now() + INTERVAL '1 hour');

-- +goose Down
SELECT remove_continuous_aggregate_policy('host_samples_daily', if_not_exists => true);
SELECT add_continuous_aggregate_policy('host_samples_daily',
  start_offset => INTERVAL '7 days', end_offset => INTERVAL '1 day',
  schedule_interval => INTERVAL '1 hour', initial_start => now() + INTERVAL '1 hour');
SELECT remove_continuous_aggregate_policy('host_samples_hourly', if_not_exists => true);
SELECT add_continuous_aggregate_policy('host_samples_hourly',
  start_offset => INTERVAL '7 days', end_offset => INTERVAL '1 hour',
  schedule_interval => INTERVAL '30 minutes', initial_start => now() + INTERVAL '30 minutes');
SELECT remove_continuous_aggregate_policy('run_samples_hourly', if_not_exists => true);
SELECT add_continuous_aggregate_policy('run_samples_hourly',
  start_offset => INTERVAL '7 days', end_offset => INTERVAL '1 hour',
  schedule_interval => INTERVAL '30 minutes', initial_start => now() + INTERVAL '30 minutes');
SELECT remove_retention_policy('events', if_exists => true);
CREATE INDEX events_run_id_idx ON events (run_id, received_at DESC);
