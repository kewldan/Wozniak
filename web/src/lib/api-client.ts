import type { components } from "./api-types";
import { mockHosts, mockJobs, mockRuns } from "./mocks";

type Schemas = components["schemas"];
export const apiMode =
  process.env.NEXT_PUBLIC_API_MODE === "real" ? "real" : "mock";
const useMocks = apiMode === "mock";
const jobsPath = "/api/v1/jobs";
const defaultRunsPageSize = 10;
const requestTimeout = 8_000;

type ErrorCode = Schemas["ErrorCode"];

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: ErrorCode | null = null,
  ) {
    super(code ? `HTTP ${status} ${code}` : `HTTP ${status}`);
  }
}

async function problemCode(response: Response): Promise<ErrorCode | null> {
  if (!response.headers.get("Content-Type")?.includes("json")) {
    return null;
  }
  try {
    const problem: Partial<Schemas["Problem"]> = await response.json();
    return problem.code ?? null;
  } catch {
    return null;
  }
}

async function getJson<T>(path: string): Promise<T> {
  const response = await fetch(path, {
    headers: { Accept: "application/json" },
    cache: "no-store",
    signal: AbortSignal.timeout(requestTimeout),
  });
  if (!response.ok) {
    throw new ApiError(response.status, await problemCode(response));
  }
  return response.json();
}

export async function getJobs(): Promise<Schemas["JobList"]> {
  return useMocks ? mockJobs : getJson(jobsPath);
}

export async function getJob(jobId: string): Promise<Schemas["Job"]> {
  if (!useMocks) {
    return getJson(`${jobsPath}/${encodeURIComponent(jobId)}`);
  }

  const job = mockJobs.items.find((item) => item.id === jobId);
  if (!job) {
    throw new ApiError(404, "not_found");
  }
  return job;
}

export async function getJobRuns(
  jobId: string,
  cursor: string | null,
  runsPageSize = defaultRunsPageSize,
): Promise<Schemas["RunPage"]> {
  if (!useMocks) {
    const path = `${jobsPath}/${encodeURIComponent(jobId)}/runs`;
    const params = new URLSearchParams({ limit: String(runsPageSize) });
    if (cursor !== null) {
      params.set("cursor", cursor);
    }
    return getJson(`${path}?${params}`);
  }

  await getJob(jobId);
  const runs = mockRuns.filter((run) => run.job_id === jobId);
  const offset =
    cursor === null ? 0 : runs.findIndex((run) => run.run_id === cursor) + 1;
  if (cursor !== null && offset === 0) {
    throw new ApiError(400, "invalid_cursor");
  }
  const durations = runs
    .map((run) => run.duration_ms)
    .filter((value) => value !== null)
    .sort((a, b) => a - b);
  const mid = Math.floor(durations.length / 2);
  const page = runs.slice(offset, offset + runsPageSize);
  return {
    median_duration_ms:
      durations.length % 2
        ? durations[mid]
        : durations.length
          ? (durations[mid - 1] + durations[mid]) / 2
          : undefined,
    items: page.map(({ start, finish, ...run }) => run),
    next_cursor:
      offset + page.length < runs.length ? (page.at(-1)?.run_id ?? null) : null,
  };
}

export async function getRun(runId: string): Promise<Schemas["RunDetail"]> {
  if (!useMocks) {
    return getJson(`/api/v1/runs/${encodeURIComponent(runId)}`);
  }

  const run = mockRuns.find((item) => item.run_id === runId);
  if (!run) {
    throw new ApiError(404, "not_found");
  }
  return run;
}

export async function getHosts(): Promise<Schemas["HostList"]> {
  return useMocks ? mockHosts : getJson("/api/v1/hosts");
}

export async function getHostMetrics(
  host: string,
): Promise<Schemas["HostMetrics"]> {
  if (!useMocks) {
    return getJson(`/api/v1/hosts/${encodeURIComponent(host)}/metrics`);
  }
  const now = Date.now();
  const hour = 60 * 60 * 1000;
  const from = Math.floor((now - 24 * hour) / hour) * hour;
  const to = Math.ceil(now / hour) * hour;
  const iso = (at: number) => new Date(at).toISOString();
  const gib = 1024 ** 3;
  function samples(at: number, index: number): Schemas["HostMetricPoint"][] {
    const variation = Math.sin(index / 2);
    return [
      {
        at: iso(at),
        metric: "uptime_seconds",
        mount: null,
        value: (48 + index) * 3600,
      },
      { at: iso(at), metric: "load1", mount: null, value: 0.6 + variation / 3 },
      { at: iso(at), metric: "load5", mount: null, value: 0.5 + variation / 4 },
      {
        at: iso(at),
        metric: "load15",
        mount: null,
        value: 0.4 + variation / 5,
      },
      {
        at: iso(at),
        metric: "memory_total_bytes",
        mount: null,
        value: 8 * gib,
      },
      {
        at: iso(at),
        metric: "memory_available_bytes",
        mount: null,
        value: (4 + variation / 2) * gib,
      },
      { at: iso(at), metric: "disk_total_bytes", mount: "/", value: 64 * gib },
      {
        at: iso(at),
        metric: "disk_available_bytes",
        mount: "/",
        value: (32 - index / 16) * gib,
      },
    ];
  }
  const online = mockHosts.items.some(
    (machine) => machine.name === host && machine.state === "online",
  );
  return {
    host,
    bucket: "hour",
    from: iso(from),
    to: iso(to),
    stale: false,
    latest: online ? samples(now, 24) : [],
    items: online
      ? Array.from({ length: (to - from) / hour }, (_, index) =>
          samples(from + index * hour, index),
        ).flat()
      : [],
  };
}
