import type { components } from "./api-types";

type Schemas = components["schemas"];
type Run = Schemas["Run"];
type Resource = {
  cpu_time_ms: number;
  peak_rss_bytes: number;
  sample_interval_ms: number;
};

const iso = (milliseconds: number) => new Date(milliseconds).toISOString();

let generatedRuns = 0;
function generatedRunId() {
  generatedRuns += 1;
  return `019aa500-0000-7000-8000-${generatedRuns.toString(16).padStart(12, "0")}`;
}

function makeRun(spec: {
  job_id: string;
  status: Run["status"];
  late?: boolean;
  started_at: string | null;
  finished_at: string | null;
  finish_due_at: string | null;
  duration_ms?: number | null;
  exit_code?: number | null;
  message?: string | null;
  host: string | null;
}): Run {
  return {
    run_id: generatedRunId(),
    job_id: spec.job_id,
    status: spec.status,
    late: spec.late ?? false,
    started_at: spec.started_at,
    finished_at: spec.finished_at,
    finish_due_at: spec.finish_due_at,
    duration_ms: spec.duration_ms ?? null,
    exit_code: spec.exit_code ?? null,
    message: spec.message ?? null,
    host: spec.host,
    start_host: spec.host,
    finish_host: spec.finished_at ? spec.host : null,
  };
}

/** Older runs for a job, newest first, with deterministic durations and failures. */
function history({
  jobId,
  beforeStart,
  count,
  everyMs,
  host,
  baseDurationMs,
  maxDurationMs,
  finishGraceMs = 0,
  failEvery = 0,
  failCode = 1,
  failMessage = null,
  lateEvery = 0,
  lateByMs = 60_000,
}: {
  jobId: string;
  beforeStart: string;
  count: number;
  everyMs: number;
  host: string | null;
  baseDurationMs: number;
  maxDurationMs: number;
  finishGraceMs?: number;
  failEvery?: number;
  failCode?: number;
  failMessage?: string | null;
  lateEvery?: number;
  lateByMs?: number;
}): Run[] {
  const before = Date.parse(beforeStart);
  return Array.from({ length: count }, (_, index) => {
    const started = before - (index + 1) * everyMs;
    const finishDue = started + maxDurationMs + finishGraceMs;
    const failed = failEvery > 0 && (index + 1) % failEvery === 0;
    const late = !failed && lateEvery > 0 && (index + 1) % lateEvery === 0;
    const variance = 0.88 + ((index * 7) % 5) * 0.06;
    const duration = failed
      ? Math.max(1500, Math.round(baseDurationMs * 0.22))
      : late
        ? maxDurationMs + finishGraceMs + lateByMs
        : Math.max(1000, Math.round(baseDurationMs * variance));
    const finished = started + duration;

    return makeRun({
      job_id: jobId,
      status: failed ? "failed" : "succeeded",
      late,
      started_at: iso(started),
      finished_at: iso(finished),
      finish_due_at: iso(finishDue),
      duration_ms: duration,
      exit_code: failed ? failCode : 0,
      message: failed ? failMessage : null,
      host,
    });
  });
}

const nightlyBackup: Run = {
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

const previousBackup: Run = {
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

const olderBackups: Run[] = Array.from({ length: 9 }, (_, index) => {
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

const reportExport: Run = {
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

const cacheRefresh: Run = {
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

const dataSync: Run = {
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

const snapshotUpload: Run = {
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

const logRotation: Run = {
  run_id: "019aa4c0-7e31-7a10-8b52-6a0d4c1e9f01",
  job_id: "log-rotation",
  status: "succeeded",
  late: false,
  started_at: "2026-11-20T11:30:00.000Z",
  finished_at: "2026-11-20T11:30:48.000Z",
  finish_due_at: "2026-11-20T11:35:00.000Z",
  duration_ms: 48000,
  exit_code: 0,
  message: null,
  host: "vm-04",
  start_host: "vm-04",
  finish_host: "vm-04",
};

const searchReindex: Run = {
  run_id: "019aa4d2-3f42-7b21-9c63-7b1e5d2f0a02",
  job_id: "search-reindex",
  status: "running",
  late: false,
  started_at: "2026-11-20T11:55:00.000Z",
  finished_at: null,
  finish_due_at: "2026-11-20T12:10:00.000Z",
  duration_ms: null,
  exit_code: null,
  message: null,
  host: "vm-05",
  start_host: "vm-05",
  finish_host: null,
};

const emailDigest: Run = {
  run_id: "019aa4b0-5d20-7c32-a174-8c2f6e3a1b03",
  job_id: "email-digest",
  status: "succeeded",
  late: true,
  started_at: "2026-11-20T09:55:00.000Z",
  finished_at: "2026-11-20T10:03:00.000Z",
  finish_due_at: "2026-11-20T10:01:00.000Z",
  duration_ms: 480000,
  exit_code: 0,
  message: null,
  host: "vm-06",
  start_host: "vm-06",
  finish_host: "vm-06",
};

const dbVacuum: Run = {
  run_id: "019aa4a1-6c10-7d43-b285-9d3a7f4b2c04",
  job_id: "db-vacuum",
  status: "failed",
  late: false,
  started_at: "2026-11-20T08:50:00.000Z",
  finished_at: "2026-11-20T09:02:00.000Z",
  finish_due_at: "2026-11-20T09:25:00.000Z",
  duration_ms: 720000,
  exit_code: 137,
  message: "Процесс остановлен: нехватка памяти",
  host: "vm-07",
  start_host: "vm-07",
  finish_host: "vm-07",
};

const sessionCleanup: Run = {
  run_id: "019aa4c8-8e50-7e54-c396-ae4b8a5c3d05",
  job_id: "session-cleanup",
  status: "succeeded",
  late: false,
  started_at: "2026-11-20T11:45:00.000Z",
  finished_at: "2026-11-20T11:45:15.000Z",
  finish_due_at: "2026-11-20T11:50:00.000Z",
  duration_ms: 15000,
  exit_code: 0,
  message: null,
  host: "vm-10",
  start_host: "vm-10",
  finish_host: "vm-10",
};

const certificateRenewal: Run = {
  run_id: "019aa4d6-9f60-7f65-d4a7-bf5c9b6d4e06",
  job_id: "certificate-renewal",
  status: "finish_overdue",
  late: true,
  started_at: "2026-11-20T11:20:00.000Z",
  finished_at: null,
  finish_due_at: "2026-11-20T11:32:00.000Z",
  duration_ms: null,
  exit_code: null,
  message: null,
  host: "vm-06",
  start_host: "vm-06",
  finish_host: null,
};

const inventorySync: Run = {
  run_id: "019aa4b4-0a70-7066-e5b8-c06dac7e5f07",
  job_id: "inventory-sync",
  status: "succeeded",
  late: false,
  started_at: "2026-11-20T09:50:00.000Z",
  finished_at: "2026-11-20T09:54:00.000Z",
  finish_due_at: "2026-11-20T09:55:00.000Z",
  duration_ms: 240000,
  exit_code: 0,
  message: null,
  host: "vm-05",
  start_host: "vm-05",
  finish_host: "vm-05",
};

const cleanupTemp: Run = {
  run_id: "019aa4ca-1b80-7177-f6c9-d17ebd8f6a08",
  job_id: "cleanup-temp",
  status: "succeeded",
  late: false,
  started_at: "2026-11-20T11:50:00.000Z",
  finished_at: "2026-11-20T11:50:25.000Z",
  finish_due_at: "2026-11-20T11:53:00.000Z",
  duration_ms: 25000,
  exit_code: 0,
  message: null,
  host: "vm-04",
  start_host: "vm-04",
  finish_host: "vm-04",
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
      monitoring_since: "2026-10-19T10:00:00.000Z",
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
    {
      id: "log-rotation",
      name: "Ротация логов",
      state: "succeeded",
      state_since: "2026-11-20T11:30:48.000Z",
      monitoring_since: "2026-11-10T10:00:00.000Z",
      settings: {
        start_interval_seconds: 3600,
        max_duration_seconds: 300,
        start_grace_seconds: 120,
        finish_grace_seconds: 0,
      },
      next_start_due_at: "2026-11-20T12:32:00.000Z",
      last_run: logRotation,
    },
    {
      id: "search-reindex",
      name: "Переиндексация поиска",
      state: "running",
      state_since: "2026-11-20T11:55:00.000Z",
      monitoring_since: "2026-11-18T10:00:00.000Z",
      settings: {
        start_interval_seconds: 1800,
        max_duration_seconds: 900,
        start_grace_seconds: 120,
        finish_grace_seconds: 0,
      },
      next_start_due_at: "2026-11-20T12:27:00.000Z",
      last_run: searchReindex,
    },
    {
      id: "email-digest",
      name: "Рассылка дайджеста",
      state: "succeeded",
      state_since: "2026-11-20T10:03:00.000Z",
      monitoring_since: "2026-10-20T10:00:00.000Z",
      settings: {
        start_interval_seconds: 86400,
        max_duration_seconds: 300,
        start_grace_seconds: 300,
        finish_grace_seconds: 60,
      },
      next_start_due_at: "2026-11-21T10:00:00.000Z",
      last_run: emailDigest,
    },
    {
      id: "db-vacuum",
      name: "Очистка базы данных",
      state: "failed",
      state_since: "2026-11-20T09:02:00.000Z",
      monitoring_since: "2026-10-20T10:00:00.000Z",
      settings: {
        start_interval_seconds: 86400,
        max_duration_seconds: 1800,
        start_grace_seconds: 300,
        finish_grace_seconds: 300,
      },
      next_start_due_at: "2026-11-21T08:55:00.000Z",
      last_run: dbVacuum,
    },
    {
      id: "session-cleanup",
      name: "Очистка сессий",
      state: "succeeded",
      state_since: "2026-11-20T11:45:15.000Z",
      monitoring_since: "2026-11-18T10:00:00.000Z",
      settings: {
        start_interval_seconds: 3600,
        max_duration_seconds: 300,
        start_grace_seconds: 60,
        finish_grace_seconds: 0,
      },
      next_start_due_at: "2026-11-20T12:46:00.000Z",
      last_run: sessionCleanup,
    },
    {
      id: "certificate-renewal",
      name: "Продление сертификатов",
      state: "finish_overdue",
      state_since: "2026-11-20T11:32:00.000Z",
      monitoring_since: "2026-11-01T10:00:00.000Z",
      settings: {
        start_interval_seconds: 43200,
        max_duration_seconds: 600,
        start_grace_seconds: 120,
        finish_grace_seconds: 120,
      },
      next_start_due_at: "2026-11-20T23:22:00.000Z",
      last_run: certificateRenewal,
    },
    {
      id: "inventory-sync",
      name: "Синхронизация склада",
      state: "start_overdue",
      state_since: "2026-11-20T10:55:00.000Z",
      monitoring_since: "2026-11-10T10:00:00.000Z",
      settings: {
        start_interval_seconds: 3600,
        max_duration_seconds: 300,
        start_grace_seconds: 300,
        finish_grace_seconds: 0,
      },
      next_start_due_at: "2026-11-20T10:55:00.000Z",
      last_run: inventorySync,
    },
    {
      id: "audit-archive",
      name: "Архивация аудита",
      state: "pending",
      state_since: "2026-11-20T11:30:00.000Z",
      monitoring_since: "2026-11-20T11:30:00.000Z",
      settings: {
        start_interval_seconds: 7200,
        max_duration_seconds: 900,
        start_grace_seconds: 120,
        finish_grace_seconds: 60,
      },
      next_start_due_at: "2026-11-20T13:32:00.000Z",
      last_run: null,
    },
    {
      id: "cleanup-temp",
      name: "Очистка временных файлов",
      state: "succeeded",
      state_since: "2026-11-20T11:50:25.000Z",
      monitoring_since: "2026-11-18T10:00:00.000Z",
      settings: {
        start_interval_seconds: 1800,
        max_duration_seconds: 120,
        start_grace_seconds: 60,
        finish_grace_seconds: 60,
      },
      next_start_due_at: "2026-11-20T12:20:30.000Z",
      last_run: cleanupTemp,
    },
  ],
};

const olderBackupHistory = history({
  jobId: "nightly-backup",
  beforeStart: "2026-11-09T03:00:00.000Z",
  count: 20,
  everyMs: 24 * 3600_000,
  host: "vm-01",
  baseDurationMs: 120_000,
  maxDurationMs: 1_800_000,
  lateEvery: 6,
});

const cacheHistory = history({
  jobId: "cache-refresh",
  beforeStart: cacheRefresh.started_at ?? "",
  count: 26,
  everyMs: 15 * 60_000,
  host: "vm-01",
  baseDurationMs: 42_000,
  maxDurationMs: 300_000,
  failEvery: 8,
  failMessage: "Кеш не обновлён",
  lateEvery: 7,
});

const dataSyncHistory = history({
  jobId: "data-sync",
  beforeStart: dataSync.started_at ?? "",
  count: 30,
  everyMs: 3600_000,
  host: null,
  baseDurationMs: 12_000,
  maxDurationMs: 300_000,
  failEvery: 5,
  failCode: 2,
  lateEvery: 7,
});

const reportExportHistory = history({
  jobId: "report-export",
  beforeStart: reportExport.started_at ?? "",
  count: 30,
  everyMs: 3600_000,
  host: "vm-01",
  baseDurationMs: 4_000,
  maxDurationMs: 300_000,
  failEvery: 4,
  failMessage: "Не удалось записать отчёт",
  lateEvery: 6,
});

const snapshotUploadHistory = history({
  jobId: "snapshot-upload",
  beforeStart: snapshotUpload.started_at ?? "",
  count: 24,
  everyMs: 15 * 60_000,
  host: "vm-01",
  baseDurationMs: 32_000,
  maxDurationMs: 60_000,
  failEvery: 9,
  failCode: 137,
  failMessage: "Снимок не загружен",
  lateEvery: 5,
});

const logRotationHistory = history({
  jobId: "log-rotation",
  beforeStart: logRotation.started_at ?? "",
  count: 30,
  everyMs: 3600_000,
  host: "vm-04",
  baseDurationMs: 48_000,
  maxDurationMs: 300_000,
  failEvery: 9,
  failMessage: "Не удалось сжать архив логов",
  lateEvery: 7,
});

const searchReindexHistory = history({
  jobId: "search-reindex",
  beforeStart: searchReindex.started_at ?? "",
  count: 28,
  everyMs: 30 * 60_000,
  host: "vm-05",
  baseDurationMs: 240_000,
  maxDurationMs: 900_000,
  failEvery: 8,
  failMessage: "Индекс поиска не обновлён",
  lateEvery: 6,
});

const emailDigestHistory = history({
  jobId: "email-digest",
  beforeStart: emailDigest.started_at ?? "",
  count: 24,
  everyMs: 24 * 3600_000,
  host: "vm-06",
  baseDurationMs: 65_000,
  maxDurationMs: 300_000,
  finishGraceMs: 60_000,
  failEvery: 6,
  failMessage: "SMTP недоступен",
  lateEvery: 5,
  lateByMs: 120_000,
});

const dbVacuumHistory = history({
  jobId: "db-vacuum",
  beforeStart: dbVacuum.started_at ?? "",
  count: 24,
  everyMs: 24 * 3600_000,
  host: "vm-07",
  baseDurationMs: 700_000,
  maxDurationMs: 1_800_000,
  finishGraceMs: 300_000,
  failEvery: 7,
  failCode: 137,
  failMessage: "Процесс остановлен: нехватка памяти",
  lateEvery: 6,
  lateByMs: 300_000,
});

const sessionCleanupHistory = history({
  jobId: "session-cleanup",
  beforeStart: sessionCleanup.started_at ?? "",
  count: 24,
  everyMs: 3600_000,
  host: "vm-10",
  baseDurationMs: 15_000,
  maxDurationMs: 300_000,
  failEvery: 8,
  failMessage: "Не удалось очистить сессии",
  lateEvery: 5,
});

const certificateRenewalHistory = history({
  jobId: "certificate-renewal",
  beforeStart: certificateRenewal.started_at ?? "",
  count: 24,
  everyMs: 12 * 3600_000,
  host: "vm-06",
  baseDurationMs: 120_000,
  maxDurationMs: 600_000,
  finishGraceMs: 120_000,
  failEvery: 7,
  failMessage: "Сертификат не обновлён",
  lateEvery: 5,
  lateByMs: 180_000,
});

const inventorySyncHistory = history({
  jobId: "inventory-sync",
  beforeStart: inventorySync.started_at ?? "",
  count: 40,
  everyMs: 3600_000,
  host: "vm-05",
  baseDurationMs: 240_000,
  maxDurationMs: 300_000,
  failEvery: 8,
  failMessage: "Склад не синхронизирован",
  lateEvery: 7,
});

const cleanupTempHistory = history({
  jobId: "cleanup-temp",
  beforeStart: cleanupTemp.started_at ?? "",
  count: 24,
  everyMs: 30 * 60_000,
  host: "vm-04",
  baseDurationMs: 25_000,
  maxDurationMs: 120_000,
  finishGraceMs: 60_000,
  failEvery: 9,
  failMessage: "Не удалось удалить временные файлы",
  lateEvery: 6,
});

const runs: Run[] = [
  cacheRefresh,
  ...cacheHistory,
  dataSync,
  ...dataSyncHistory,
  nightlyBackup,
  previousBackup,
  ...olderBackups,
  ...olderBackupHistory,
  reportExport,
  ...reportExportHistory,
  snapshotUpload,
  ...snapshotUploadHistory,
  logRotation,
  ...logRotationHistory,
  searchReindex,
  ...searchReindexHistory,
  emailDigest,
  ...emailDigestHistory,
  dbVacuum,
  ...dbVacuumHistory,
  sessionCleanup,
  ...sessionCleanupHistory,
  certificateRenewal,
  ...certificateRenewalHistory,
  inventorySync,
  ...inventorySyncHistory,
  cleanupTemp,
  ...cleanupTempHistory,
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
    {
      name: "vm-04",
      state: "online",
      state_since: "2026-11-17T14:03:18.000Z",
      last_checked_at: "2026-11-20T11:59:54.000Z",
      last_seen_at: "2026-11-20T11:59:54.000Z",
      agent_version: "v1.0.0",
      agent_started_at: "2026-11-17T14:02:51.000Z",
      error: null,
    },
    {
      name: "vm-05",
      state: "online",
      state_since: "2026-11-16T07:45:10.000Z",
      last_checked_at: "2026-11-20T11:59:58.000Z",
      last_seen_at: "2026-11-20T11:59:58.000Z",
      agent_version: "v1.0.0",
      agent_started_at: "2026-11-16T07:44:39.000Z",
      error: null,
    },
    {
      name: "vm-06",
      state: "online",
      state_since: "2026-11-19T22:12:04.000Z",
      last_checked_at: "2026-11-20T11:59:50.000Z",
      last_seen_at: "2026-11-20T11:59:50.000Z",
      agent_version: "v1.1.0",
      agent_started_at: "2026-11-14T09:20:00.000Z",
      error: null,
    },
    {
      name: "vm-07",
      state: "agent_down",
      state_since: "2026-11-20T11:44:12.000Z",
      last_checked_at: "2026-11-20T11:59:53.000Z",
      last_seen_at: "2026-11-20T11:43:57.000Z",
      agent_version: "v1.0.0",
      agent_started_at: "2026-11-18T21:30:06.000Z",
      error: "agent rejected the token",
    },
    {
      name: "vm-08",
      state: "unknown",
      state_since: "2026-11-20T11:55:00.000Z",
      last_checked_at: null,
      last_seen_at: null,
      agent_version: null,
      agent_started_at: null,
      error: null,
    },
    {
      name: "vm-09",
      state: "unreachable",
      state_since: "2026-11-20T10:12:33.000Z",
      last_checked_at: "2026-11-20T11:59:49.000Z",
      last_seen_at: "2026-11-20T10:12:18.000Z",
      agent_version: "v1.0.0",
      agent_started_at: "2026-11-04T12:10:00.000Z",
      error: "no route to host",
    },
    {
      name: "vm-10",
      state: "online",
      state_since: "2026-11-13T05:22:44.000Z",
      last_checked_at: "2026-11-20T11:59:51.000Z",
      last_seen_at: "2026-11-20T11:59:51.000Z",
      agent_version: "v1.0.0",
      agent_started_at: "2026-11-13T05:22:05.000Z",
      error: null,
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

function numericHash(text: string) {
  let hash = 2166136261;
  for (let index = 0; index < text.length; index += 1) {
    hash ^= text.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return hash >>> 0;
}

const mockResources: Record<string, Resource> = {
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

for (const run of runs) {
  if (
    run.run_id in mockResources ||
    run.run_id === previousBackup.run_id ||
    !run.started_at ||
    !run.finished_at ||
    run.duration_ms === null
  ) {
    continue;
  }
  const hash = numericHash(run.run_id);
  const cpuPercent = 12 + (hash % 58);
  mockResources[run.run_id] = {
    cpu_time_ms: Math.max(
      1000,
      Math.round((run.duration_ms * cpuPercent) / 100),
    ),
    peak_rss_bytes: (35 + (hash % 120)) * bytesPerMiB,
    sample_interval_ms: sampleInterval,
  };
}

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
