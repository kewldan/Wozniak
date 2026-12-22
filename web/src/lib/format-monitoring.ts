import { UTCDate } from "@date-fns/utc";
import { formatDistanceStrict } from "date-fns";
import { ru } from "date-fns/locale/ru";
import type { components } from "./api-types";

const seconds = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 3 });

export type TimePreferences = { mode: "auto" | "absolute"; timeZone: string };

const timeFormatters = new Map<
  string,
  ReturnType<typeof createTimeFormatters>
>();

function createTimeFormatters(timeZone: string) {
  const clock: Intl.DateTimeFormatOptions = {
    timeZone,
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  };
  return {
    clock: new Intl.DateTimeFormat("ru", clock),
    zone: new Intl.DateTimeFormat("en", {
      timeZone,
      timeZoneName: "shortOffset",
    }),
    date: new Intl.DateTimeFormat("ru", {
      timeZone,
      day: "numeric",
      month: "short",
      year: "numeric",
    }),
    dateShort: new Intl.DateTimeFormat("ru", {
      timeZone,
      day: "numeric",
      month: "short",
    }),
    clockSeconds: new Intl.DateTimeFormat("ru", {
      ...clock,
      second: "2-digit",
    }),
    year: new Intl.DateTimeFormat("ru", { timeZone, year: "numeric" }),
  };
}

function getTimeFormatters(timeZone: string) {
  const existing = timeFormatters.get(timeZone);
  if (existing) return existing;
  const formatters = createTimeFormatters(timeZone);
  timeFormatters.set(timeZone, formatters);
  return formatters;
}

export function formatClock(date: Date, timeZone: string) {
  const { clock } = getTimeFormatters(timeZone);
  return clock.format(date);
}

export function formatZone(date: Date, timeZone: string) {
  const { zone } = getTimeFormatters(timeZone);
  const offset = zone
    .formatToParts(date)
    .find(({ type }) => type === "timeZoneName")?.value;
  return offset?.replace(/^GMT\+0$/, "UTC").replace("GMT", "UTC") ?? timeZone;
}

export function formatCompactTime(
  value: string,
  serverTime: string,
  timeZone: string,
) {
  const date = new Date(value);
  const {
    clock,
    dateShort,
    date: fullDate,
    year,
  } = getTimeFormatters(timeZone);
  const sameYear = year.format(date) === year.format(new Date(serverTime));
  return `${(sameYear ? dateShort : fullDate).format(date)} · ${clock.format(date)}`;
}

export function formatTimestamp(
  value: string,
  now?: string,
  { mode, timeZone }: TimePreferences = { mode: "auto", timeZone: "UTC" },
) {
  const date = new UTCDate(value);
  const reference = new UTCDate(now ?? Date.now());
  const distance = Math.abs(date.getTime() - reference.getTime());
  const { date: dateFormat, clockSeconds } = getTimeFormatters(timeZone);
  const absolute = `${dateFormat.format(date)}, ${clockSeconds.format(date)} ${formatZone(date, timeZone)}`;
  const relative =
    distance < 1_000
      ? "сейчас"
      : formatDistanceStrict(date, reference, {
          addSuffix: true,
          locale: ru,
          roundingMethod: "floor",
        });

  return mode === "auto" && distance < 86_400_000
    ? { text: relative, alternate: absolute }
    : { text: absolute, alternate: relative };
}

export function formatDuration(milliseconds: number | null) {
  return milliseconds === null
    ? "—"
    : `${seconds.format(milliseconds / 1000)} с`;
}

export function formatRunDuration(run: components["schemas"]["Run"]) {
  return run.started_at === null || run.finished_at === null
    ? "—"
    : formatDuration(run.duration_ms);
}

export function formatInterval(seconds: number) {
  const units = [
    [Math.floor(seconds / 3600), "ч"],
    [Math.floor((seconds % 3600) / 60), "мин"],
    [seconds % 60, "с"],
  ] as const;

  return (
    units
      .filter(([amount]) => amount > 0)
      .map(([amount, unit]) => `${amount} ${unit}`)
      .join(" ") || "0 с"
  );
}
