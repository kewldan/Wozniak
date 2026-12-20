import type { components } from "./api-types";

type Schemas = components["schemas"];

const nightlyBackup: Schemas["Run"] = {
  run_id: "019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61",
  job_id: "nightly-backup",
  status: "succeeded",
  late: false,
  started_at: "2026-11-20T03:00:00.530Z",
  finished_at: "2026-11-20T03:02:42.010Z",
  finish_due_at: "2026-11-20T03:30:00.530Z",
  duration_ms: 161495,
  exit_code: 0,
  message: null,
  host: "vm-01",
  start_host: "vm-01",
  finish_host: "vm-01",
};

const previousBackup: Schemas["Run"] = {
  run_id: "019a9c8a-2b11-7f05-8d3a-c1e47b90f2d8",
  job_id: "nightly-backup",
  status: "succeeded",
  late: true,
  started_at: "2026-11-19T03:00:00.480Z",
  finished_at: "2026-11-19T03:41:12.300Z",
  finish_due_at: "2026-11-19T03:30:00.480Z",
  duration_ms: 2471790,
  exit_code: 0,
  message: null,
  host: "vm-01",
  start_host: "vm-01",
  finish_host: "vm-02",
};

const olderBackups: Schemas["Run"][] = Array.from({ length: 9 }, (_, index) => {
  const startedAt = Date.UTC(2026, 10, 18 - index, 3);

  return {
    run_id: `019a9700-0000-7000-8000-${String(index + 1).padStart(12, "0")}`,
    job_id: "nightly-backup",
    status: "succeeded",
    late: false,
    started_at: new Date(startedAt).toISOString(),
    finished_at: new Date(startedAt + 120_000).toISOString(),
    finish_due_at: new Date(startedAt + 1_800_000).toISOString(),
    duration_ms: 120_000,
    exit_code: 0,
    message: null,
    host: "vm-01",
    start_host: "vm-01",
    finish_host: "vm-01",
  };
});

const backupWithoutStart: Schemas["RunDetail"] = {
  run_id: "019a9700-0000-7000-8000-000000000010",
  job_id: "nightly-backup",
  status: "succeeded",
  late: false,
  started_at: null,
  finished_at: "2026-11-09T03:02:00.000Z",
  finish_due_at: null,
  duration_ms: null,
  exit_code: 0,
  message: "Резервная копия сохранена",
  host: "vm-01",
  start_host: null,
  finish_host: "vm-01",
  start: null,
  finish: {
    occurred_at: "2026-11-09T03:02:00.000Z",
    received_at: "2026-11-09T03:02:00.000Z",
    host: "vm-01",
    message: "Резервная копия сохранена",
    reported_duration_ms: 120_000,
  },
};

const reportExport: Schemas["Run"] = {
  run_id: "019aa3b2-1d40-7e8f-a0c4-6b7e9d2f1a35",
  job_id: "report-export",
  status: "failed",
  late: false,
  started_at: "2026-11-20T10:10:00.000Z",
  finished_at: "2026-11-20T10:10:03.250Z",
  finish_due_at: "2026-11-20T10:15:00.000Z",
  duration_ms: 3180,
  exit_code: 1,
  message: "Не удалось записать отчёт",
  host: "vm-01",
  start_host: "vm-01",
  finish_host: "vm-01",
};

const cacheRefresh: Schemas["Run"] = {
  run_id: "019aa3e3-9bc0-7af3-8f47-87007664f398",
  job_id: "cache-refresh",
  status: "running",
  late: false,
  started_at: "2026-11-20T11:58:00.000Z",
  finished_at: null,
  finish_due_at: "2026-11-20T12:03:00.000Z",
  duration_ms: null,
  exit_code: null,
  message: null,
  host: "vm-01",
  start_host: "vm-01",
  finish_host: null,
};

const dataSync: Schemas["Run"] = {
  run_id: "019aa3d4-f600-70d3-a85a-13960a7c5a8c",
  job_id: "data-sync",
  status: "failed",
  late: false,
  started_at: "2026-11-20T11:42:00.000Z",
  finished_at: "2026-11-20T11:42:12.000Z",
  finish_due_at: "2026-11-20T11:47:00.000Z",
  duration_ms: 12000,
  exit_code: 2,
  message: null,
  host: null,
  start_host: null,
  finish_host: null,
};

const snapshotUpload: Schemas["Run"] = {
  run_id: "019aa3d3-2140-727c-b997-8dc3b4689901",
  job_id: "snapshot-upload",
  status: "finish_overdue",
  late: true,
  started_at: "2026-11-20T11:40:00.000Z",
  finished_at: null,
  finish_due_at: "2026-11-20T11:41:00.000Z",
  duration_ms: null,
  exit_code: null,
  message: null,
  host: "vm-01",
  start_host: "vm-01",
  finish_host: null,
};

export const mockJobs: Schemas["JobList"] = {
  server_time: "2026-11-20T12:00:00.000Z",
  items: [
    {
      id: "cache-refresh",
      name: "Обновление кеша",
      state: "running",
      state_since: "2026-11-20T11:58:00.000Z",
      monitoring_since: "2026-11-18T10:00:00.000Z",
      settings: {
        start_interval_seconds: 900,
        max_duration_seconds: 300,
        start_grace_seconds: 60,
        finish_grace_seconds: 0,
      },
      next_start_due_at: "2026-11-20T12:14:00.000Z",
      last_run: cacheRefresh,
    },
    {
      id: "daily-summary",
      name: "Дневная сводка",
      state: "pending",
      state_since: "2026-11-20T11:00:00.000Z",
      monitoring_since: "2026-11-20T11:00:00.000Z",
      settings: {
        start_interval_seconds: 86400,
        max_duration_seconds: 300,
        start_grace_seconds: 300,
        finish_grace_seconds: 120,
      },
      next_start_due_at: "2026-11-21T11:05:00.000Z",
      last_run: null,
    },
    {
      id: "data-sync",
      name: "Синхронизация данных",
      state: "failed",
      state_since: "2026-11-20T11:42:12.000Z",
      monitoring_since: "2026-11-18T10:00:00.000Z",
      settings: {
        start_interval_seconds: 3600,
        max_duration_seconds: 300,
        start_grace_seconds: 300,
        finish_grace_seconds: 0,
      },
      next_start_due_at: "2026-11-20T12:47:00.000Z",
      last_run: dataSync,
    },
    {
      id: "nightly-backup",
      name: "Ночной бэкап (тест)",
      state: "succeeded",
      state_since: "2026-11-20T03:02:42.010Z",
      monitoring_since: "2026-11-08T10:00:00.000Z",
      settings: {
        start_interval_seconds: 86400,
        max_duration_seconds: 1800,
        start_grace_seconds: 600,
        finish_grace_seconds: 0,
      },
      next_start_due_at: "2026-11-21T03:10:00.530Z",
      last_run: nightlyBackup,
    },
    {
      id: "report-export",
      name: "Экспорт отчётов",
      state: "start_overdue",
      state_since: "2026-11-20T11:15:00.000Z",
      monitoring_since: "2026-11-18T10:00:00.000Z",
      settings: {
        start_interval_seconds: 3600,
        max_duration_seconds: 300,
        start_grace_seconds: 300,
        finish_grace_seconds: 0,
      },
      next_start_due_at: "2026-11-20T11:15:00.000Z",
      last_run: reportExport,
    },
    {
      id: "snapshot-upload",
      name: "Загрузка снимка базы",
      state: "finish_overdue",
      state_since: "2026-11-20T11:41:00.000Z",
      monitoring_since: "2026-11-18T10:00:00.000Z",
      settings: {
        start_interval_seconds: 900,
        max_duration_seconds: 60,
        start_grace_seconds: 60,
        finish_grace_seconds: 0,
      },
      next_start_due_at: "2026-11-20T11:56:00.000Z",
      last_run: snapshotUpload,
    },
  ],
};

const runs: Schemas["Run"][] = [
  cacheRefresh,
  dataSync,
  nightlyBackup,
  previousBackup,
  ...olderBackups,
  reportExport,
  snapshotUpload,
];

export const mockRuns: Schemas["RunDetail"][] = [
  ...runs.map((run) => ({
    ...run,
    start: run.started_at
      ? {
          occurred_at: run.started_at,
          received_at: run.started_at,
          host: run.start_host,
          message: null,
        }
      : null,
    finish:
      run.finished_at && run.duration_ms !== null
        ? {
            occurred_at: run.finished_at,
            received_at: run.finished_at,
            host: run.finish_host,
            message: run.message,
            reported_duration_ms: run.duration_ms,
          }
        : null,
  })),
  backupWithoutStart,
];

const end = Date.parse(mockJobs.server_time);
const start = end - 7 * 24 * 3600_000;
for (const job of mockJobs.items) {
  const finished = mockRuns.filter((run) => {
    if (run.job_id !== job.id || !run.finished_at) return false;
    const at = Date.parse(run.finished_at);
    return at >= start && at < end;
  });
  if (finished.length)
    job.weekly_success_percent =
      (100 * finished.filter((run) => run.exit_code === 0).length) /
      finished.length;
}

export const mockHosts: Schemas["HostList"] = {
  server_time: "2026-11-20T12:00:00.000Z",
  items: [
    {
      name: "vm-01",
      state: "online",
      state_since: "2026-11-18T09:14:30.000Z",
      last_checked_at: "2026-11-20T11:59:52.000Z",
      last_seen_at: "2026-11-20T11:59:52.000Z",
      agent_version: "v1.0.0",
      agent_started_at: "2026-11-18T09:14:05.000Z",
      error: null,
    },
    {
      name: "vm-02",
      state: "agent_down",
      state_since: "2026-11-20T11:50:22.000Z",
      last_checked_at: "2026-11-20T11:59:55.000Z",
      last_seen_at: "2026-11-20T11:50:07.000Z",
      agent_version: "v1.0.0",
      agent_started_at: "2026-11-19T17:02:11.000Z",
      error: "connection refused",
    },
    {
      name: "vm-03",
      state: "unreachable",
      state_since: "2026-11-20T08:41:07.000Z",
      last_checked_at: "2026-11-20T11:59:57.000Z",
      last_seen_at: "2026-11-20T08:40:52.000Z",
      agent_version: "v0.9.0",
      agent_started_at: "2026-11-10T06:00:00.000Z",
      error: "no answer within 3 s",
    },
  ],
};

const bytesPerMiB = 1024 ** 2;
const sampleInterval = 20_000;
const backupSamples = [
  [26, 46],
  [56, 62],
  [81, 75],
  [113, 88],
  [91, 82],
  [67, 73],
  [43, 58],
  [18, 49],
].map(([cpu_percent, memory], index) => {
  const offset_ms = (index + 1) * sampleInterval;
  return {
    at: new Date(
      Date.parse(nightlyBackup.started_at ?? "") + offset_ms,
    ).toISOString(),
    offset_ms,
    cpu_percent,
    rss_bytes: memory * bytesPerMiB,
  };
});

const mockResources: Record<
  string,
  { cpu_time_ms: number; peak_rss_bytes: number; sample_interval_ms: number }
> = {
  [nightlyBackup.run_id]: {
    cpu_time_ms: backupSamples.reduce(
      (total, sample) => total + (sample.cpu_percent * sampleInterval) / 100,
      0,
    ),
    peak_rss_bytes: 88 * bytesPerMiB,
    sample_interval_ms: sampleInterval,
  },
  ...Object.fromEntries(
    olderBackups.slice(0, 5).map((run, i) => [
      run.run_id,
      {
        cpu_time_ms: 30_000 + i * 2000,
        peak_rss_bytes: (65 + 3 * i) * bytesPerMiB,
        sample_interval_ms: sampleInterval,
      },
    ]),
  ),
};

export function mockRunMetrics(run: Schemas["Run"]): Schemas["RunMetrics"] {
  const resources = mockResources[run.run_id];
  return {
    run_id: run.run_id,
    job_id: run.job_id,
    cpu_time_ms: resources?.cpu_time_ms ?? null,
    peak_rss_bytes: resources?.peak_rss_bytes ?? null,
    sample_interval_ms: resources?.sample_interval_ms ?? null,
    samples: run.run_id === nightlyBackup.run_id ? backupSamples : [],
  };
}
