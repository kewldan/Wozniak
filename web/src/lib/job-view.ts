import type { components } from "./api-types";
import {
  formatCompactTime,
  formatInterval,
  formatUtcClock,
} from "./format-monitoring";
export type Job = components["schemas"]["Job"];
const priority = {
  start_overdue: 0,
  finish_overdue: 1,
  failed: 2,
  running: 3,
  succeeded: 4,
  pending: 5,
};
export const issue = (j: Job) => priority[j.state] < 3;
export function deadline(j: Job) {
  const run = j.last_run;
  if (
    run?.finish_due_at &&
    !run.finished_at &&
    (j.state === "running" || j.state === "finish_overdue")
  )
    return { label: "Завершение", at: run.finish_due_at };
  return { label: "Старт", at: j.next_start_due_at };
}
export function shortTime(at: string, now: string) {
  return at.slice(0, 10) === now.slice(0, 10)
    ? formatUtcClock(new Date(at))
    : formatCompactTime(at, now);
}
export function relative(at: string, now: string) {
  const diff = Date.parse(at) - Date.parse(now);
  const minutes = Math.floor(Math.abs(diff) / 60000);
  const amount = minutes ? formatInterval(minutes * 60) : "менее минуты";
  return diff < 0
    ? `просрочка ${amount}`
    : minutes
      ? `через ${amount}`
      : "менее минуты до срока";
}
export function reason(j: Job) {
  const r = j.last_run;
  switch (j.state) {
    case "start_overdue":
      return "Пропущен контрольный срок старта";
    case "finish_overdue":
      return "Сервер ждёт завершения";
    case "pending":
      return "Первый запуск";
    case "running":
      return "Запуск ещё не завершён";
    default:
      return r?.exit_code != null ? `Код выхода ${r.exit_code}` : "";
  }
}
export const columns = [
  "Задача",
  "Статус",
  "Последний запуск (UTC)",
  "Длительность",
  "Контрольный срок (UTC)",
];
function key(j: Job, column: number) {
  const r = j.last_run,
    t = r?.started_at ?? r?.finished_at;
  return [
    j.name,
    priority[j.state],
    t ? Date.parse(t) : null,
    r?.started_at && r.finished_at ? r.duration_ms : null,
    Date.parse(deadline(j).at),
  ][column];
}
export function orderJobs(items: Job[], column = 1, descending = false) {
  return [...items].sort((a, b) => {
    const x = key(a, column),
      y = key(b, column);
    if (x == null) return y == null ? 0 : 1;
    if (y == null) return -1;
    const cmp =
      typeof x === "number" && typeof y === "number"
        ? x - y
        : String(x).localeCompare(String(y), "ru");
    return (descending ? -cmp : cmp) || a.name.localeCompare(b.name, "ru");
  });
}
