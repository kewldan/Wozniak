import { ApiError, type ErrorCode } from "./api-error";
import type { components, operations } from "./api-types";
import { recordServerTime } from "./server-clock";

type Schemas = components["schemas"];
type RunsQuery = NonNullable<operations["listJobRuns"]["parameters"]["query"]>;

export type RunFilters = Pick<RunsQuery, "status" | "late" | "order">;
export type RunPageOptions = RunFilters & {
  cursor?: string | null;
  limit?: number;
  includeMedian?: boolean;
  signal?: AbortSignal;
};

// next.config.ts always sets the mode, so real builds drop the mock module.
const mockApi =
  process.env.NEXT_PUBLIC_API_MODE === "mock"
    ? () => import("./mock-api")
    : null;

const jobsPath = "/api/v1/jobs";
const defaultRunsPageSize = 20;
const jobTrendLimit = 50;
const requestTimeout = 8_000;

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

async function getJson<T>(path: string, signal?: AbortSignal): Promise<T> {
  const timeout = AbortSignal.timeout(requestTimeout);
  const response = await fetch(path, {
    headers: { Accept: "application/json" },
    cache: "no-store",
    signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
  });
  if (!response.ok) {
    const retryAfter = Number(response.headers.get("Retry-After"));
    throw new ApiError(
      response.status,
      await problemCode(response),
      retryAfter > 0 ? retryAfter * 1000 : null,
    );
  }
  return response.json();
}

async function getTimed<T extends { server_time: string }>(path: string) {
  const sentAt = Date.now();
  const data = await getJson<T>(path);
  recordServerTime(data.server_time, sentAt, Date.now());
  return data;
}

export async function getJobs(): Promise<Schemas["JobList"]> {
  if (mockApi) return (await mockApi()).getJobs();
  return getTimed(jobsPath);
}

export async function getJob(jobId: string): Promise<Schemas["Job"]> {
  if (mockApi) return (await mockApi()).getJob(jobId);
  return getJson(`${jobsPath}/${encodeURIComponent(jobId)}`);
}

export async function getJobRuns(
  jobId: string,
  options: RunPageOptions = {},
): Promise<Schemas["RunPage"]> {
  if (mockApi) return (await mockApi()).getJobRuns(jobId, options);
  const { cursor, limit = defaultRunsPageSize, status, late, order } = options;
  const params = new URLSearchParams({ limit: String(limit) });
  if (options.includeMedian === false) params.set("include_median", "false");
  if (status) params.set("status", status);
  if (late !== undefined) params.set("late", String(late));
  if (order) params.set("order", order);
  if (cursor) params.set("cursor", cursor);
  return getJson(
    `${jobsPath}/${encodeURIComponent(jobId)}/runs?${params}`,
    options.signal,
  );
}

export async function getRun(runId: string): Promise<Schemas["RunDetail"]> {
  if (mockApi) return (await mockApi()).getRun(runId);
  return getJson(`/api/v1/runs/${encodeURIComponent(runId)}`);
}

export async function getHosts(): Promise<Schemas["HostList"]> {
  if (mockApi) return (await mockApi()).getHosts();
  return getTimed("/api/v1/hosts");
}

export async function getRunMetrics(
  runId: string,
): Promise<Schemas["RunMetrics"]> {
  if (mockApi) return (await mockApi()).getRunMetrics(runId);
  return getJson(`/api/v1/runs/${encodeURIComponent(runId)}/metrics`);
}

export async function getJobTrend(jobId: string): Promise<Schemas["JobTrend"]> {
  if (mockApi) return (await mockApi()).getJobTrend(jobId);
  return getJson(
    `${jobsPath}/${encodeURIComponent(jobId)}/trend?limit=${jobTrendLimit}`,
  );
}

export async function getHostMetrics(
  host: string,
): Promise<Schemas["HostMetrics"]> {
  if (mockApi) return (await mockApi()).getHostMetrics(host);
  return getJson(`/api/v1/hosts/${encodeURIComponent(host)}/metrics`);
}
