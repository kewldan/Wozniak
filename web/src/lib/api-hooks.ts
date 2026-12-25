import { useEffect, useRef } from "react";
import useSWR from "swr";
import {
  getHostMetrics,
  getHosts,
  getJob,
  getJobRuns,
  getJobs,
  getJobTrend,
  getRun,
  getRunMetrics,
  type RunFilters,
} from "./api-client";
import { onErrorRetry } from "./retry-policy";
import { serverNow } from "./server-clock";

const pollInterval = 10_000;
/** Job list on detail pages: only a name and the server clock are needed. */
export const backgroundInterval = 60_000;

const updatedAt = new Map<string, number>();

function useApi<Data>(
  key: string,
  load: () => Promise<Data>,
  {
    interval = pollInterval,
    keepPreviousData = true,
  }: {
    interval?: number | ((data: Data | undefined) => number);
    keepPreviousData?: boolean;
  } = {},
) {
  const { data, error, isLoading, mutate } = useSWR<Data, unknown>(
    key,
    async () => {
      const result = await load();
      updatedAt.set(key, serverNow());
      return result;
    },
    { refreshInterval: interval, keepPreviousData, onErrorRetry },
  );
  return { data, error, isLoading, mutate, updatedAt: updatedAt.get(key) };
}

export function useJobs(interval = pollInterval) {
  return useApi("jobs", getJobs, { interval });
}

export function useJob(jobId: string) {
  return useApi(`job ${jobId}`, () => getJob(jobId));
}

export type RunsView = {
  filters: RunFilters;
  size: number;
  cursor: string | null;
  from: number | null;
};

export function useJobRuns(jobId: string, view: RunsView) {
  const { filters, size, cursor, from } = view;
  const key = JSON.stringify([filters, size, cursor]);
  const { data, ...rest } = useApi(`job-runs ${jobId} ${key}`, async () => ({
    ...(await getJobRuns(jobId, { ...filters, cursor, limit: size })),
    key,
    from,
  }));
  // While another page loads, `data` is still the previous one.
  return { data, isCurrent: data?.key === key, ...rest };
}

export function useRun(runId: string) {
  return useApi(`run ${runId}`, () => getRun(runId), {
    interval: (run) => (run?.finished_at ? 0 : pollInterval),
  });
}

export function useHosts() {
  return useApi("hosts", getHosts);
}

export function useRunMetrics(runId: string, finished: boolean) {
  const result = useApi(`run-metrics ${runId}`, () => getRunMetrics(runId), {
    interval: finished ? 0 : pollInterval,
    keepPreviousData: false,
  });
  const { mutate } = result;
  const wasFinished = useRef(finished);
  useEffect(() => {
    // The last samples arrive with the finish: load them once more.
    if (finished && !wasFinished.current) void mutate();
    wasFinished.current = finished;
  }, [finished, mutate]);
  return result;
}

export function useJobTrend(jobId: string) {
  return useApi(`job-trend ${jobId}`, () => getJobTrend(jobId), {
    keepPreviousData: false,
  });
}

export function useHostMetrics(host: string) {
  return useApi(`host-metrics ${host}`, () => getHostMetrics(host), {
    interval: 30_000,
    keepPreviousData: false,
  });
}
