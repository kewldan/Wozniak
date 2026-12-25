import assert from "node:assert/strict";
import { test } from "node:test";
import { getJobRuns, getJobTrend, getRunMetrics } from "./mock-api";
import { mockJobs } from "./mocks";

const backup = mockJobs.items.find(
  (job) => job.id === "nightly-backup",
)?.last_run;

test("run metrics use milliseconds and bytes and allow CPU above one core", async () => {
  assert.ok(backup);
  const metrics = await getRunMetrics(backup.run_id);
  assert.equal(metrics.samples[0]?.offset_ms, 20000);
  assert.equal(Math.max(...metrics.samples.map((s) => s.cpu_percent)), 113);
  assert.equal(metrics.peak_rss_bytes, 88 * 1024 ** 2);
});

test("trends preserve chronological order, late runs and missing memory", async () => {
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

test("mock history supports filters, order and page size", async () => {
  const job = "nightly-backup";
  const late = await getJobRuns(job, { late: true });
  assert.ok(late.items.length > 0 && late.items.every((run) => run.late));
  assert.equal((await getJobRuns(job, { status: "failed" })).items.length, 0);

  const all = (await getJobRuns(job, { limit: 100 })).items;
  const first = await getJobRuns(job, { order: "oldest", limit: 5 });
  assert.equal(first.items.length, 5);
  assert.equal(first.items[0].run_id, all.at(-1)?.run_id);
  const second = await getJobRuns(job, {
    order: "oldest",
    limit: 5,
    cursor: first.next_cursor,
  });
  assert.equal(second.items[0].run_id, all.at(-6)?.run_id);
});
