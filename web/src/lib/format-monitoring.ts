import { UTCDate } from "@date-fns/utc";
import { formatDistanceStrict } from "date-fns";
import { ru } from "date-fns/locale/ru";
import type { components } from "./api-types";

const seconds = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 3 });

/** "auto" shows clock time in lists, "relative" shows the age instead. */
export type TimePreferences = { mode: "auto" | "relative"; timeZone: string };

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
  let formatters: ReturnType<typeof createTimeFormatters>;
  try {
    formatters = createTimeFormatters(timeZone);
  } catch {
    // Older browsers reject offsets such as "+03:00".
    formatters = createTimeFormatters("UTC");
  }
  timeFormatters.set(timeZone, formatters);
  return formatters;
}

export function isTimeZoneSupported(timeZone: string) {
  try {
    new Intl.DateTimeFormat("en", { timeZone });
    return true;
  } catch {
    return false;
  }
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

function shortDate(date: Date, reference: Date, timeZone: string) {
  const formatters = getTimeFormatters(timeZone);
  const sameYear =
    formatters.year.format(date) === formatters.year.format(reference);
  return (sameYear ? formatters.dateShort : formatters.date)
    .format(date)
    .replace(/\s*г\.$/, "");
}

/** "23:21" today, "4 дек., 18:31" this year, "4 дек. 2025, 18:31" before. */
export function formatListTime(
  value: string,
  now: string | number,
  timeZone: string,
) {
  const date = new Date(value);
  const reference = new Date(now);
  const { clock, date: day } = getTimeFormatters(timeZone);
  return day.format(date) === day.format(reference)
    ? clock.format(date)
    : `${shortDate(date, reference, timeZone)}, ${clock.format(date)}`;
}

/** Chart axes always show the day: one axis may cover several of them. */
export function formatAxisTime(value: string, now: string, timeZone: string) {
  const date = new Date(value);
  const { clock } = getTimeFormatters(timeZone);
  return `${shortDate(date, new Date(now), timeZone)}, ${clock.format(date)}`;
}

/**
 * Full time with seconds and zone, and the distance from now. `past` marks
 * events that have already happened: a clock difference must not turn them
 * into future ones.
 */
export function formatTimestamp(
  value: string,
  now: string | number | undefined,
  timeZone: string,
  { past = false }: { past?: boolean } = {},
) {
  const date = new UTCDate(value);
  const current = new UTCDate(now || Date.now());
  const reference = past && current < date ? date : current;
  const distance = Math.abs(date.getTime() - reference.getTime());
  const { date: dateFormat, clockSeconds } = getTimeFormatters(timeZone);
  return {
    full: `${dateFormat.format(date)}, ${clockSeconds.format(date)} ${formatZone(date, timeZone)}`,
    relative:
      distance < 1_000
        ? "сейчас"
        : formatDistanceStrict(date, reference, {
            addSuffix: true,
            locale: ru,
            roundingMethod: "floor",
          }),
  };
}

/** "3,18 с", "2 мин 41 с", "26 ч 5 мин": precise below a minute only. */
export function formatDuration(milliseconds: number | null) {
  if (milliseconds === null) return "—";
  return milliseconds < 60_000
    ? `${seconds.format(milliseconds / 1000)} с`
    : formatInterval(Math.floor(milliseconds / 1000));
}

export function formatExactDuration(milliseconds: number | null) {
  const short = formatDuration(milliseconds);
  return milliseconds === null || milliseconds < 60_000
    ? short
    : `${short} (${seconds.format(milliseconds / 1000)} с)`;
}

export function runDuration(run: components["schemas"]["Run"]) {
  return run.started_at === null || run.finished_at === null
    ? null
    : run.duration_ms;
}

export function formatRunDuration(run: components["schemas"]["Run"]) {
  return formatDuration(runDuration(run));
}

export function formatInterval(seconds: number) {
  // Intervals up to two days stay in hours, as they are set in the config.
  const days = seconds >= 172_800 ? Math.floor(seconds / 86_400) : 0;
  const rest = seconds - days * 86_400;
  const units = [
    [days, "дн."],
    [Math.floor(rest / 3600), "ч"],
    [Math.floor((rest % 3600) / 60), "мин"],
    [rest % 60, "с"],
  ] as const;

  return (
    units
      .filter(([amount]) => amount > 0)
      .map(([amount, unit]) => `${amount} ${unit}`)
      .join(" ") || "0 с"
  );
}

const percent = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 1 });

/** Only a full success is 100 %, and only a full failure is 0 %. */
export function formatPercent(value: number | undefined) {
  if (value === undefined) return "—";
  const shown =
    value > 0 && value < 0.1 ? 0.1 : Math.floor(value * 10 + 1e-6) / 10;
  return `${percent.format(value < 100 ? Math.min(shown, 99.9) : 100)} %`;
}
