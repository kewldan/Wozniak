import assert from "node:assert/strict";
import { test } from "node:test";
import { apiMode, getJobTrend, getRunMetrics } from "./api-client";
import { mockJobs } from "./mocks";

const backup = mockJobs.items.find(
  (job) => job.id === "nightly-backup",
)?.last_run;
test("run metrics use milliseconds and bytes and allow CPU above one core", {
  skip: apiMode !== "mock",
}, async () => {
  assert.ok(backup);
  const metrics = await getRunMetrics(backup.run_id);
  assert.equal(metrics.samples[0]?.offset_ms, 20000);
  assert.equal(Math.max(...metrics.samples.map((s) => s.cpu_percent)), 113);
  assert.equal(metrics.peak_rss_bytes, 88 * 1024 ** 2);
});
test("trends preserve chronological order, late runs and missing memory", {
  skip: apiMode !== "mock",
}, async () => {
  const { items } = await getJobTrend("nightly-backup");
  assert.ok(
    items.every(
      (run, i) =>
        !i ||
        Date.parse(run.finished_at) >= Date.parse(items[i - 1].finished_at),
    ),
  );
  assert.equal(items.at(-1)?.run_id, backup?.run_id);
  assert.equal(items.at(-2)?.late, true);
  assert.equal(items.at(-2)?.peak_rss_bytes, null);
});
