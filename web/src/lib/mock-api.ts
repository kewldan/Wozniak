import type { RunPageOptions } from "./api-client";
import { ApiError } from "./api-error";
import type { components } from "./api-types";
import { mockHosts, mockJobs, mockRunMetrics, mockRuns } from "./mocks";
import { fixServerTime } from "./server-clock";

type Schemas = components["schemas"];

export async function getJobs(): Promise<Schemas["JobList"]> {
  fixServerTime(mockJobs.server_time);
  return mockJobs;
}

export async function getJob(jobId: string): Promise<Schemas["Job"]> {
  const job = mockJobs.items.find((item) => item.id === jobId);
  if (!job) throw new ApiError(404, "not_found");
  return job;
}

function median(values: number[]) {
  const sorted = values.toSorted((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  if (sorted.length % 2) return sorted[mid];
  return sorted.length ? (sorted[mid - 1] + sorted[mid]) / 2 : undefined;
}

export async function getJobRuns(
  jobId: string,
  {
    cursor,
    limit = 20,
    includeMedian = true,
    status,
    late,
    order,
  }: RunPageOptions = {},
): Promise<Schemas["RunPage"]> {
  await getJob(jobId);
  const eventTime = (run: Schemas["Run"]) =>
    Date.parse(run.started_at ?? run.finished_at ?? "") || 0;
  const all = mockRuns
    .filter((run) => run.job_id === jobId)
    .toSorted((a, b) => eventTime(b) - eventTime(a));
  const runs = all.filter(
    (run) =>
      (status === undefined || run.status === status) &&
      (late === undefined || run.late === late),
  );
  if (order === "oldest") runs.reverse();
  const offset = cursor
    ? runs.findIndex((run) => run.run_id === cursor) + 1
    : 0;
  if (cursor && offset === 0) throw new ApiError(400, "invalid_cursor");
  const page = runs.slice(offset, offset + limit);
  return {
    median_duration_ms: includeMedian
      ? median(all.flatMap((run) => run.duration_ms ?? []))
      : undefined,
    items: page.map(({ start, finish, ...run }) => run),
    next_cursor:
      offset + page.length < runs.length ? (page.at(-1)?.run_id ?? null) : null,
  };
}

export async function getRun(runId: string): Promise<Schemas["RunDetail"]> {
  const run = mockRuns.find((item) => item.run_id === runId);
  if (!run) throw new ApiError(404, "not_found");
  return run;
}

export async function getHosts(): Promise<Schemas["HostList"]> {
  fixServerTime(mockHosts.server_time);
  return mockHosts;
}

export async function getRunMetrics(
  runId: string,
): Promise<Schemas["RunMetrics"]> {
  return mockRunMetrics(await getRun(runId));
}

export async function getJobTrend(jobId: string): Promise<Schemas["JobTrend"]> {
  await getJob(jobId);
  const items = mockRuns
    .flatMap((run) => {
      if (
        run.job_id !== jobId ||
        !run.finish ||
        run.exit_code === null ||
        (run.status !== "succeeded" && run.status !== "failed")
      ) {
        return [];
      }

      const duration = run.finish.reported_duration_ms;
      const metrics = mockRunMetrics(run);
      const point: Schemas["TrendPoint"] = {
        run_id: run.run_id,
        finished_at: run.finish.received_at,
        status: run.status,
        late: run.late,
        exit_code: run.exit_code,
        duration_ms: duration,
        cpu_time_ms: metrics.cpu_time_ms,
        avg_cpu_percent:
          metrics.cpu_time_ms === null || duration === 0
            ? null
            : (metrics.cpu_time_ms / duration) * 100,
        peak_rss_bytes: metrics.peak_rss_bytes,
      };
      return [point];
    })
    .sort((a, b) => a.finished_at.localeCompare(b.finished_at));

  return { job_id: jobId, items };
}

export async function getHostMetrics(
  host: string,
): Promise<Schemas["HostMetrics"]> {
  const now = Date.parse(mockHosts.server_time);
  const hour = 60 * 60 * 1000;
  const machine = mockHosts.items.find((item) => item.name === host);
  const observed = machine?.last_seen_at
    ? Date.parse(machine.last_seen_at)
    : null;
  const anchor = machine?.state === "online" ? now : observed;
  const from = Math.floor((now - 24 * hour) / hour) * hour;
  const to = Math.ceil(now / hour) * hour;
  const iso = (at: number) => new Date(at).toISOString();
  const gib = 1024 ** 3;
  const seed =
    [...host].reduce((total, character) => total + character.charCodeAt(0), 0) %
    11;
  function samples(at: number, index: number): Schemas["HostMetricPoint"][] {
    const variation = Math.sin((index + seed) / 2.5);
    const totalMemory = (6 + (seed % 3) * 2) * gib;
    const totalDisk = (48 + (seed % 4) * 16) * gib;
    const point = (
      metric: Schemas["HostMetricPoint"]["metric"],
      value: number,
      mount: string | null = null,
    ) => ({ at: iso(at), metric, mount, value });
    return [
      point("uptime_seconds", (24 + index + seed) * 3600),
      point("load1", 0.4 + seed / 8 + variation / 3),
      point("load5", 0.35 + seed / 9 + variation / 4),
      point("load15", 0.3 + seed / 10 + variation / 5),
      point("memory_total_bytes", totalMemory),
      point(
        "memory_available_bytes",
        totalMemory * (0.42 + variation / 12 + seed / 40),
      ),
      point("disk_total_bytes", totalDisk, "/"),
      point(
        "disk_available_bytes",
        totalDisk * (0.5 - index / 120 + seed / 80),
        "/",
      ),
    ];
  }
  const end = Math.floor((anchor ?? now) / hour) * hour;
  const count =
    anchor === null
      ? 0
      : Math.max(0, Math.min(25, Math.floor((end - from) / hour) + 1));
  const lastIndex =
    anchor === null ? 0 : Math.max(0, Math.floor((anchor - from) / hour));
  return {
    host,
    bucket: "hour",
    from: iso(from),
    to: iso(to),
    stale:
      machine !== undefined && machine.state !== "online" && anchor !== null,
    latest: anchor !== null ? samples(anchor, lastIndex) : [],
    items: Array.from({ length: count }, (_, index) =>
      samples(from + index * hour, index),
    ).flat(),
  };
}
