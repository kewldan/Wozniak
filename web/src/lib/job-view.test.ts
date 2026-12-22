import assert from "node:assert/strict";
import { test } from "node:test";
import { formatTimestamp } from "./format-monitoring";
import { deadline, issue, orderJobs } from "./job-view";
import { mockJobs } from "./mocks";

const { items } = mockJobs;
function job(id: string) {
  const value = items.find((j) => j.id === id);
  assert.ok(value);
  return value;
}
test("unfinished runs show the finish deadline even if the next start is also overdue", () => {
  const j = job("snapshot-upload");
  assert.equal(deadline(j).at, j.last_run?.finish_due_at);
});
test("completed and pending jobs use the start deadline", () => {
  for (const id of ["report-export", "daily-summary", "nightly-backup"]) {
    const j = job(id);
    assert.equal(deadline(j).at, j.next_start_due_at);
  }
});
test("default order puts problems first without mutating the API response", () => {
  const copy = [...items];
  assert.deepEqual(orderJobs(items).map(issue), [
    true,
    true,
    true,
    false,
    false,
    false,
  ]);
  assert.deepEqual(items, copy);
});
test("unknown durations stay last in either sort direction", () => {
  for (const descending of [false, true]) {
    const sorted = orderJobs(items, 3, descending);
    assert.equal(sorted.at(-1)?.last_run?.duration_ms ?? null, null);
    assert.ok(sorted[0].last_run?.duration_ms);
  }
});

test("timestamps switch to absolute UTC at 24 hours, regardless of calendar day", () => {
  const now = "2026-11-21T00:00:00Z";
  assert.deepEqual(formatTimestamp("2026-11-20T00:00:01Z", now), {
    text: "23 часа назад",
    alternate: "20 нояб. 2026 г., 00:00:01 UTC",
  });
  assert.deepEqual(formatTimestamp("2026-11-20T00:00:00Z", now), {
    text: "20 нояб. 2026 г., 00:00:00 UTC",
    alternate: "1 день назад",
  });
  assert.equal(
    formatTimestamp("2026-11-21T00:03:00Z", now).text,
    "через 3 минуты",
  );
  assert.equal(
    formatTimestamp("2026-11-22T00:00:00Z", now).alternate,
    "через 1 день",
  );
});

test("absolute mode uses the selected time zone and its daylight-saving offset", () => {
  const preferences = {
    mode: "absolute",
    timeZone: "America/New_York",
  } as const;
  const now = "2026-07-01T04:05:00Z";
  const value = "2026-07-01T03:59:00Z";
  const formatted = formatTimestamp(value, now, preferences);
  assert.match(formatted.text, /^30 июн.*23:59:00 UTC-4$/);
  assert.equal(formatted.alternate, "6 минут назад");
});
