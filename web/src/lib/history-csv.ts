import { getJobRuns } from "./api-client";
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

function cell(value: Run[keyof Run]) {
  if (typeof value !== "string") return String(value ?? "");
  // Keep spreadsheet programs from interpreting untrusted text as a formula.
  const prefix = /^\s*[=+@-]/.test(value) ? "'" : "";
  return `"${prefix}${value.replaceAll('"', '""')}"`;
}

export async function historyCsv(
  jobId: string,
  readPage = getJobRuns,
  onProgress?: (loaded: number) => void,
) {
  let loaded = 0;
  const parts = [`\uFEFF${columns.join(",")}\r\n`];
  let cursor: string | null = null;
  do {
    const page: components["schemas"]["RunPage"] = await readPage(
      jobId,
      cursor,
      100,
      { includeMedian: false },
    );
    parts.push(
      page.items
        .map((run) => `${columns.map((key) => cell(run[key])).join(",")}\r\n`)
        .join(""),
    );
    loaded += page.items.length;
    onProgress?.(loaded);
    cursor = page.next_cursor;
  } while (cursor !== null);
  return new Blob(parts, { type: "text/csv;charset=utf-8" });
}
