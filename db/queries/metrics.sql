-- name: InsertRunResources :execrows
INSERT INTO run_resources (
  run_id, job_id, cpu_time_ms, peak_rss_bytes, sample_interval_ms
) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (run_id) DO NOTHING;

-- name: InsertRunSamples :copyfrom
INSERT INTO run_samples (
  at, run_id, job_id, offset_ms, cpu_time_ms, cpu_percent, rss_bytes
) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetRunResources :one
SELECT * FROM run_resources WHERE run_id = $1;

-- name: ListRunSamples :many
SELECT * FROM run_samples WHERE run_id = $1 ORDER BY at;

-- name: ListJobTrend :many
SELECT
  r.run_id,
  r.finish_received_at::timestamptz AS finished_at,
  r.exit_code::smallint AS exit_code,
  r.reported_duration_ms::bigint AS duration_ms,
  r.late,
  rr.cpu_time_ms,
  rr.peak_rss_bytes
FROM runs r
LEFT JOIN run_resources rr ON rr.run_id = r.run_id
WHERE r.job_id = sqlc.arg(job_id) AND r.finish_received_at IS NOT NULL
ORDER BY r.finish_received_at DESC, r.run_id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListRunBuckets :many
SELECT
  date_bin(sqlc.arg(step)::interval, finish_received_at,
    '2000-01-01 00:00:00+00'::timestamptz)::timestamptz AS bucket,
  count(*)::integer AS runs,
  (count(*) FILTER (WHERE exit_code <> 0))::integer AS failed,
  (count(*) FILTER (WHERE late))::integer AS late,
  round(avg(reported_duration_ms))::bigint AS avg_duration_ms,
  max(reported_duration_ms)::bigint AS max_duration_ms
FROM runs
WHERE job_id = sqlc.arg(job_id)
  AND finish_received_at >= sqlc.arg(range_from)::timestamptz
  AND finish_received_at < sqlc.arg(range_to)::timestamptz
GROUP BY 1
ORDER BY 1;

-- name: ListHourlySampleBuckets :many
SELECT
  bucket::timestamptz AS bucket,
  (cpu_percent_sum / samples)::double precision AS avg_cpu_percent,
  max_rss_bytes::bigint AS max_rss_bytes
FROM run_samples_hourly
WHERE job_id = sqlc.arg(job_id)
  AND bucket >= sqlc.arg(range_from)::timestamptz
  AND bucket < sqlc.arg(range_to)::timestamptz
ORDER BY bucket;

-- name: ListDailySampleBuckets :many
SELECT
  bucket::timestamptz AS bucket,
  (cpu_percent_sum / samples)::double precision AS avg_cpu_percent,
  max_rss_bytes::bigint AS max_rss_bytes
FROM run_samples_daily
WHERE job_id = sqlc.arg(job_id)
  AND bucket >= sqlc.arg(range_from)::timestamptz
  AND bucket < sqlc.arg(range_to)::timestamptz
ORDER BY bucket;
