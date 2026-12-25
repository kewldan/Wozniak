import assert from "node:assert/strict";
import { test } from "node:test";
import {
  formatDuration,
  formatExactDuration,
  formatInterval,
  formatListTime,
  formatPercent,
  formatTimestamp,
  isTimeZoneSupported,
} from "./format-monitoring";

const space = (text: string) => text.replace(/\s/g, " ");

test("lists show the time today and add only the needed part of the date", () => {
  const now = "2026-12-05T12:00:00Z";
  const list = (value: string) => space(formatListTime(value, now, "UTC"));
  assert.equal(list("2026-12-05T23:21:40Z"), "23:21");
  assert.equal(list("2026-12-04T18:31:07Z"), "4 дек., 18:31");
  assert.equal(list("2026-12-06T00:00:00Z"), "6 дек., 00:00");
  assert.equal(list("2025-12-04T18:31:07Z"), "4 дек. 2025, 18:31");
});

test("list days follow the selected zone around midnight", () => {
  const now = "2026-12-04T21:30:00Z"; // 5 December, 00:30 in Moscow
  const list = (value: string, zone: string) =>
    space(formatListTime(value, now, zone));
  assert.equal(list("2026-12-04T21:00:00Z", "+03:00"), "00:00");
  assert.equal(list("2026-12-04T20:59:59Z", "+03:00"), "4 дек., 23:59");
  assert.equal(list("2026-12-04T20:59:59Z", "UTC"), "20:59");
  assert.equal(list("2026-12-31T21:30:00Z", "+03:00"), "1 янв. 2027, 00:30");
});

test("full time has seconds, zone and distance", () => {
  const now = "2026-11-21T00:00:00Z";
  assert.deepEqual(formatTimestamp("2026-11-20T00:00:01Z", now, "UTC"), {
    full: "20 нояб. 2026 г., 00:00:01 UTC",
    relative: "23 часа назад",
  });
  assert.equal(
    formatTimestamp("2026-11-21T00:03:00Z", now, "UTC").relative,
    "через 3 минуты",
  );
});

test("the selected time zone keeps its daylight-saving offset", () => {
  const { full, relative } = formatTimestamp(
    "2026-07-01T03:59:00Z",
    "2026-07-01T04:05:00Z",
    "America/New_York",
  );
  assert.match(full, /^30 июн.*23:59:00 UTC-4$/);
  assert.equal(relative, "6 минут назад");
});

test("received events are never in the future", () => {
  const value = "2026-11-21T00:00:07Z";
  const now = "2026-11-21T00:00:00Z";
  const relative = (past: boolean) =>
    formatTimestamp(value, now, "UTC", { past }).relative;
  assert.equal(relative(true), "сейчас");
  assert.equal(relative(false), "через 7 секунд");
});

test("an unsupported zone falls back to UTC", () => {
  assert.equal(isTimeZoneSupported("Mars/Olympus"), false);
  assert.match(
    formatTimestamp("2026-11-20T00:00:01Z", 0, "Mars/Olympus").full,
    /00:00:01 UTC$/,
  );
});

test("durations are precise below a minute and readable above it", () => {
  assert.equal(formatDuration(null), "—");
  assert.equal(formatDuration(3180), "3,18 с");
  assert.equal(formatDuration(161_495), "2 мин 41 с");
  assert.equal(formatDuration(864_000_123), "10 дн.");
  assert.equal(
    space(formatExactDuration(2_471_790)),
    "41 мин 11 с (2 471,79 с)",
  );
  assert.equal(formatInterval(86_400), "24 ч");
  assert.equal(formatInterval(0), "0 с");
});

test("percentages never round up to a full success or down to a failure", () => {
  const show = (value?: number) => space(formatPercent(value));
  assert.equal(show(99.95), "99,9 %");
  assert.equal(show(99.99999), "99,9 %");
  assert.equal(show(100), "100 %");
  assert.equal(show(0.01), "0,1 %");
  assert.equal(show(0), "0 %");
  assert.equal(show(66.7), "66,7 %");
  assert.equal(show(), "—");
});
