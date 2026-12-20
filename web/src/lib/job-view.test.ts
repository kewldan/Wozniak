import assert from "node:assert/strict";
import { test } from "node:test";
import { formatEndTime } from "./format-monitoring";
import { deadline, issue, orderJobs, relative, shortTime } from "./job-view";
import { mockJobs } from "./mocks";

const { items, server_time: now } = mockJobs;
function job(id: string) {
  const value = items.find((j) => j.id === id);
  assert.ok(value);
  return value;
}
test("unfinished runs show the finish deadline even if the next start is also overdue", () => {
  const j = job("snapshot-upload");
  assert.equal(deadline(j).at, j.last_run?.finish_due_at);
  assert.equal(relative(deadline(j).at, now), "просрочка 19 мин");
  assert.equal(relative(deadline(job("cache-refresh")).at, now), "через 3 мин");
});
test("completed and pending jobs use the start deadline", () => {
  for (const id of ["report-export", "daily-summary", "nightly-backup"]) {
    const j = job(id);
    assert.equal(deadline(j).at, j.next_start_due_at);
  }
  assert.equal(
    relative(deadline(job("report-export")).at, now),
    "просрочка 45 мин",
  );
  assert.match(shortTime(deadline(job("daily-summary")).at, now), /21 .*11:05/);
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

test("finish time only omits the date within the same UTC day", () => {
  const start = "2026-11-20T23:59:58Z";
  assert.equal(formatEndTime(start, "2026-11-20T23:59:59Z"), "23:59:59");
  assert.match(formatEndTime(start, "2026-11-21T00:00:01Z"), /^21 .*00:00:01$/);
  assert.match(formatEndTime(null, start), /^20 .*23:59:58$/);
  assert.equal(formatEndTime(start, null), "—");
});
