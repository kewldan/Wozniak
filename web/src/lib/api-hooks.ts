import useSWR from "swr";
import {
  ApiError,
  getHostMetrics,
  getHosts,
  getJob,
  getJobRuns,
  getJobs,
  getJobTrend,
  getRun,
  getRunMetrics,
} from "./api-client";

const options = {
  refreshInterval: 10_000,
  keepPreviousData: true,
  errorRetryInterval: 2_500,
  shouldRetryOnError: (error: unknown) =>
    !(error instanceof ApiError && error.status >= 400 && error.status < 500),
};

export function useJobs() {
  return useSWR("jobs", getJobs, options);
}

export function useJob(jobId: string) {
  return useSWR(["job", jobId], ([, id]) => getJob(id), options);
}

export function useJobRuns(jobId: string, cursor: string | null) {
  return useSWR(
    ["job-runs", jobId, cursor],
    ([, id, pageCursor]) => getJobRuns(id, pageCursor),
    options,
  );
}

export function useRun(runId: string) {
  return useSWR(["run", runId], ([, id]) => getRun(id), options);
}

export function useHosts() {
  return useSWR("hosts", getHosts, options);
}

export function useRunMetrics(runId: string) {
  return useSWR(["run-metrics", runId], ([, id]) => getRunMetrics(id), {
    ...options,
    keepPreviousData: false,
  });
}

export function useJobTrend(jobId: string) {
  return useSWR(["job-trend", jobId], ([, id]) => getJobTrend(id), {
    ...options,
    keepPreviousData: false,
  });
}

export function useHostMetrics(host: string) {
  return useSWR(["host-metrics", host], ([, name]) => getHostMetrics(name), {
    ...options,
    refreshInterval: 30_000,
    keepPreviousData: false,
  });
}
