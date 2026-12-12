import type { components } from "./api-types";
import { mockHosts, mockJobs, mockRuns } from "./mocks";

type Schemas = components["schemas"];
export const apiMode =
  process.env.NEXT_PUBLIC_API_MODE === "real" ? "real" : "mock";
const useMocks = apiMode === "mock";
const jobsPath = "/api/v1/jobs";
const runsPageSize = 10;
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
  const page = runs.slice(offset, offset + runsPageSize);
  return {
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
