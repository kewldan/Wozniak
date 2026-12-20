import { UTCDate } from "@date-fns/utc";
import { format, formatDistanceStrict } from "date-fns";
import { ru } from "date-fns/locale/ru";
import type { components } from "./api-types";

const seconds = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 3 });

export function formatUtcClock(date: Date) {
  return format(new UTCDate(date.getTime()), "HH:mm", { locale: ru });
}

export function formatCompactTime(value: string, serverTime: string) {
  const date = new UTCDate(value);
  const sameYear =
    date.getUTCFullYear() === new UTCDate(serverTime).getUTCFullYear();
  return format(date, sameYear ? "d MMM · HH:mm" : "d MMM yyyy · HH:mm", {
    locale: ru,
  });
}

export function formatAgo(value: string, serverTime: string) {
  return formatDistanceStrict(new UTCDate(value), new UTCDate(serverTime), {
    addSuffix: true,
    locale: ru,
  });
}

export function formatTime(value: string | null) {
  return value === null
    ? "—"
    : format(new UTCDate(value), "d MMM yyyy 'г.,' HH:mm:ss", { locale: ru });
}

export function formatEndTime(start: string | null, end: string | null) {
  if (
    !start ||
    !end ||
    new UTCDate(start).toISOString().slice(0, 10) !==
      new UTCDate(end).toISOString().slice(0, 10)
  )
    return formatTime(end);
  return format(new UTCDate(end), "HH:mm:ss");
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
