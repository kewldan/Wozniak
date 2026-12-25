import type { components } from "./api-types";

type Schemas = components["schemas"];
export type Job = Schemas["Job"];
export type JobState = Schemas["JobState"];
export type RunStatus = Schemas["RunStatus"];

/** Problems first; the order of the states is also the default job order. */
const states: Record<
  JobState,
  { label: string; hint?: string; words: string }
> = {
  start_overdue: {
    label: "Нет запуска",
    hint: "Задача не стартовала в ожидаемое время",
    words: "просрочен старт нет ожидаемого запуска",
  },
  finish_overdue: {
    label: "Нет завершения",
    hint: "Нет подтверждения завершения в срок: старт получен, финиш не пришёл",
    words:
      "просрочен финиш завершение зависла нет подтверждения завершения в срок",
  },
  failed: { label: "Ошибка", words: "сбой упала" },
  running: { label: "Выполняется", words: "в работе запущена" },
  succeeded: { label: "Успешно", words: "успех" },
  pending: { label: "Ожидает запуска", words: "ожидание" },
};

export const jobStates = Object.keys(states) as JobState[];
export const runStatuses: RunStatus[] = [
  "failed",
  "finish_overdue",
  "running",
  "succeeded",
];

function isKnown(state: string): state is JobState {
  return Object.hasOwn(states, state);
}

/** The server may be newer than the panel and send a state it does not know. */
export function stateLabel(state: string) {
  return isKnown(state) ? states[state].label : "Неизвестно";
}

/** Full explanation for the shortened state labels. */
export function stateHint(state: string) {
  return isKnown(state) ? states[state].hint : undefined;
}

function priority(state: string) {
  // Unknown states go right after the problems, so that they are noticed.
  return isKnown(state) ? jobStates.indexOf(state) : 2.5;
}

export const issue = (job: Job) => priority(job.state) <= 2;

export function deadline(job: Job) {
  const run = job.last_run;
  if (
    run?.finish_due_at &&
    !run.finished_at &&
    (job.state === "running" || job.state === "finish_overdue")
  )
    return { label: "завершение", at: run.finish_due_at };
  return { label: "старт", at: job.next_start_due_at };
}

/** A running job is not late for its next start, even past that deadline. */
export function deadlinePassed(job: Job, now: number) {
  const { at, label } = deadline(job);
  if (label === "старт" && job.state === "running") return false;
  return Date.parse(at) < now;
}

/**
 * A job that was removed and came back is pending again, but keeps its old
 * last run. That run says nothing about the job now.
 */
export const hasOldRun = (job: Job) =>
  job.state === "pending" && job.last_run !== null;

/** What happened and what to check, for the states that need attention. */
export function advice(
  state: string,
  {
    jobId,
    host,
    code,
  }: { jobId: string; host?: string | null; code?: number | null },
) {
  const machine = host ? `на машине ${host}` : "на машине задачи";
  switch (state) {
    case "start_overdue":
      return `Задача не стартовала в срок. Проверьте ${machine} таймер или cron и связь jobrun с сервером.`;
    case "finish_overdue":
      return `Старт получен, а завершение — нет. Команда могла зависнуть, машина — выключиться, а событие — не дойти. Проверьте процесс ${machine}.`;
    case "failed":
      return `Команда завершилась с кодом ${code ?? "—"}. Посмотрите её вывод ${machine}: journalctl -u jobrun@${jobId}.`;
    default:
      return null;
  }
}

export const sortKeys = [
  "state",
  "name",
  "run",
  "duration",
  "deadline",
  "success",
] as const;
export type SortKey = (typeof sortKeys)[number];
export type JobSort = { key: SortKey; desc: boolean };

export const sortLabels: Record<SortKey, string> = {
  state: "Состояние",
  name: "Задача",
  run: "Последний запуск",
  duration: "Длительность",
  deadline: "Контрольный срок",
  success: "Успешно за 7 дней",
};

/** The direction that puts the interesting jobs on top. */
export const startsDescending = (key: SortKey) =>
  key === "run" || key === "duration";

function sortValue(job: Job, key: SortKey): string | number | null {
  const run = job.last_run;
  const seen = run?.started_at ?? run?.finished_at;
  switch (key) {
    case "name":
      return job.name;
    case "run":
      return seen ? Date.parse(seen) : null;
    case "duration":
      return run?.started_at && run.finished_at ? run.duration_ms : null;
    case "deadline":
      return Date.parse(deadline(job).at);
    case "success":
      return job.weekly_success_percent ?? null;
    default:
      return priority(job.state);
  }
}

export function orderJobs(items: Job[], key: SortKey = "state", desc = false) {
  return items.toSorted((a, b) => {
    const x = sortValue(a, key);
    const y = sortValue(b, key);
    if (x === null || y === null) {
      if (x !== y) return x === null ? 1 : -1;
      return a.name.localeCompare(b.name, "ru");
    }
    const order =
      typeof x === "number" && typeof y === "number"
        ? x - y
        : String(x).localeCompare(String(y), "ru");
    return (desc ? -order : order) || a.name.localeCompare(b.name, "ru");
  });
}

export type StateFilter = JobState | "problems" | null;
export type JobFilters = {
  query: string;
  state: StateFilter;
  host: string | null;
};

function jobHosts(job: Job) {
  const run = job.last_run;
  return [run?.host, run?.start_host, run?.finish_host].filter(
    (host) => host != null,
  );
}

const normalize = (text: string) => text.toLowerCase().replaceAll("ё", "е");

function searchText(job: Job) {
  const run = job.last_run;
  return normalize(
    [
      job.name,
      job.id,
      stateLabel(job.state),
      isKnown(job.state) ? states[job.state].words : "",
      run && !hasOldRun(job) ? stateLabel(run.status) : "",
      run?.exit_code != null ? `код ${run.exit_code}` : "",
      run?.message ?? "",
      ...jobHosts(job),
    ].join(" "),
  );
}

export function filterJobs(jobs: Job[], { query, state, host }: JobFilters) {
  const words = normalize(query).split(/\s+/).filter(Boolean);
  return jobs.filter((job) => {
    if (state === "problems" ? !issue(job) : state && job.state !== state)
      return false;
    if (host && !jobHosts(job).includes(host)) return false;
    if (!words.length) return true;
    const text = searchText(job);
    return words.every((word) => text.includes(word));
  });
}

export function hostNames(jobs: Job[]) {
  return [...new Set(jobs.flatMap(jobHosts))].sort((a, b) =>
    a.localeCompare(b, "ru", { numeric: true }),
  );
}
