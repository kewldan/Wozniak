import { getJobRuns, type RunFilters } from "./api-client";
import { ApiError } from "./api-error";
import type { components } from "./api-types";

type Run = components["schemas"]["Run"];
const columns = [
  "run_id",
  "job_id",
  "status",
  "late",
  "started_at",
  "finished_at",
  "finish_due_at",
  "duration_ms",
  "exit_code",
  "host",
  "start_host",
  "finish_host",
  "message",
] as const satisfies readonly (keyof Run)[];

// Excel with Russian settings splits columns by semicolons only.
const delimiter = ";";
const attempts = 3;

function cell(value: Run[keyof Run]) {
  if (typeof value !== "string") return String(value ?? "");
  // Keep spreadsheet programs from interpreting untrusted text as a formula.
  const prefix = /^\s*[=+@-]/.test(value) ? "'" : "";
  return `"${prefix}${value.replaceAll('"', '""')}"`;
}

function pause(delay: number, signal?: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    const abort = () => {
      clearTimeout(timer);
      reject(signal?.reason);
    };
    const timer = setTimeout(() => {
      signal?.removeEventListener("abort", abort);
      resolve();
    }, delay);
    signal?.addEventListener("abort", abort, { once: true });
  });
}

async function withRetry<T>(
  load: () => Promise<T>,
  retryDelay: number,
  signal?: AbortSignal,
) {
  for (let attempt = 1; ; attempt++) {
    signal?.throwIfAborted();
    try {
      return await load();
    } catch (error) {
      signal?.throwIfAborted();
      const rejected =
        error instanceof ApiError && error.status < 500 && error.status !== 429;
      if (rejected || attempt === attempts) throw error;
      await pause(retryDelay * attempt, signal);
    }
  }
}

export async function historyCsv(
  jobId: string,
  {
    filters = {},
    signal,
    onProgress,
    readPage = getJobRuns,
    retryDelay = 1_000,
  }: {
    filters?: RunFilters;
    signal?: AbortSignal;
    onProgress?: (loaded: number) => void;
    readPage?: typeof getJobRuns;
    retryDelay?: number;
  } = {},
) {
  let loaded = 0;
  const parts = [`\uFEFF${columns.join(delimiter)}\r\n`];
  let cursor: string | null = null;
  do {
    const options = {
      ...filters,
      cursor,
      limit: 100,
      includeMedian: false,
      signal,
    };
    const page: components["schemas"]["RunPage"] = await withRetry(
      () => readPage(jobId, options),
      retryDelay,
      signal,
    );
    signal?.throwIfAborted();
    parts.push(
      page.items
        .map(
          (run) =>
            `${columns.map((key) => cell(run[key])).join(delimiter)}\r\n`,
        )
        .join(""),
    );
    loaded += page.items.length;
    onProgress?.(loaded);
    cursor = page.next_cursor;
  } while (cursor !== null);
  return new Blob(parts, { type: "text/csv;charset=utf-8" });
}
