import assert from "node:assert/strict";
import { test } from "node:test";
import { type Host, viewHosts } from "./host-view";
import {
  advice,
  deadline,
  deadlinePassed,
  filterJobs,
  hasOldRun,
  hostNames,
  issue,
  type Job,
  orderJobs,
  stateLabel,
} from "./job-view";
import { mockHosts, mockJobs } from "./mocks";

const { items } = mockJobs;
const any = { query: "", state: null, host: null };
const ids = (jobs: Job[]) => jobs.map((job) => job.id);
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
  const ordered = orderJobs(items);
  const issues = ordered.filter(issue).length;
  assert.ok(issues > 0 && issues < ordered.length);
  assert.deepEqual(
    ordered.map((item) => issue(item)),
    ordered.map((_, index) => index < issues),
  );
  assert.deepEqual(items, copy);
});

test("missing values stay last in either sort direction", () => {
  for (const desc of [false, true]) {
    const byDuration = orderJobs(items, "duration", desc);
    assert.equal(byDuration.at(-1)?.last_run?.duration_ms ?? null, null);
    assert.ok(byDuration[0].last_run?.duration_ms);
    const bySuccess = orderJobs(items, "success", desc);
    assert.equal(bySuccess.at(-1)?.weekly_success_percent, undefined);
    assert.notEqual(bySuccess[0].weekly_success_percent, undefined);
  }
});

test("an unknown state is shown right after the problems", () => {
  const strange = {
    ...job("cache-refresh"),
    state: "paused",
  } as unknown as Job;
  assert.equal(stateLabel("paused"), "Неизвестно");
  assert.equal(stateLabel("toString"), "Неизвестно");
  assert.equal(issue(strange), false);
  const sorted = orderJobs([...items, strange]);
  assert.equal(sorted.indexOf(strange), items.filter(issue).length);
  assert.equal(filterJobs([strange], { ...any, query: "кеша" }).length, 1);
  assert.equal(advice("paused", { jobId: "x" }), null);
});

test("search covers names, ids, machines, messages and state wording", () => {
  const search = (query: string) => ids(filterJobs(items, { ...any, query }));
  assert.deepEqual(search("отчетов"), ["report-export"]);
  assert.deepEqual(search("DATA-sync"), ["data-sync"]);
  assert.deepEqual(search("не удалось записать"), ["report-export"]);
  assert.deepEqual(search("ожидает"), ["daily-summary", "audit-archive"]);
  assert.deepEqual(search("просрочен финиш"), [
    "snapshot-upload",
    "certificate-renewal",
  ]);
  assert.equal(search("vm-01").length, 4);
  assert.deepEqual(search("код 2"), ["data-sync"]);
  assert.deepEqual(search("нет такого"), []);
});

test("state and machine filters combine", () => {
  assert.equal(
    filterJobs(items, { ...any, state: "problems" }).length,
    items.filter(issue).length,
  );
  assert.deepEqual(ids(filterJobs(items, { ...any, state: "failed" })), [
    "data-sync",
    "db-vacuum",
  ]);
  assert.deepEqual(
    ids(filterJobs(items, { query: "", state: "problems", host: "vm-01" })),
    ["report-export", "snapshot-upload"],
  );
  assert.deepEqual(hostNames(items), [
    "vm-01",
    "vm-04",
    "vm-05",
    "vm-06",
    "vm-07",
    "vm-10",
  ]);
});

test("machines show problems first, or sort by name", () => {
  const names = (hosts: Host[]) => hosts.map((host) => host.name);
  const hosts = [
    ...mockHosts.items,
    {
      ...mockHosts.items[0],
      name: "vm-11",
      state: "sleeping" as Host["state"],
    },
  ];
  assert.deepEqual(names(viewHosts(hosts, { state: null, sort: "state" })), [
    "vm-03",
    "vm-09",
    "vm-02",
    "vm-07",
    "vm-11",
    "vm-08",
    "vm-01",
    "vm-04",
    "vm-05",
    "vm-06",
    "vm-10",
  ]);
  assert.deepEqual(names(viewHosts(hosts, { state: null, sort: "name" })), [
    "vm-01",
    "vm-02",
    "vm-03",
    "vm-04",
    "vm-05",
    "vm-06",
    "vm-07",
    "vm-08",
    "vm-09",
    "vm-10",
    "vm-11",
  ]);
  assert.equal(viewHosts(hosts, { state: "problems", sort: "name" }).length, 4);
});

test("a returned job is pending, whatever its old run looks like", () => {
  const old = job("snapshot-upload").last_run;
  const returned: Job = { ...job("daily-summary"), last_run: old };
  assert.equal(old?.status, "finish_overdue");
  assert.equal(hasOldRun(returned), true);
  assert.equal(hasOldRun(job("daily-summary")), false);
  assert.equal(issue(returned), false);
  assert.deepEqual(deadline(returned), {
    label: "старт",
    at: returned.next_start_due_at,
  });
  assert.equal(advice(returned.state, { jobId: returned.id }), null);
  assert.equal(
    filterJobs([returned], { ...any, query: "нет подтверждения" }).length,
    0,
  );
  assert.equal(orderJobs([...items, returned]).at(-1)?.state, "pending");
});

test("a running job past its start deadline is not marked as missed", () => {
  const running: Job = {
    ...job("cache-refresh"),
    next_start_due_at: "2026-11-20T11:59:00.000Z",
  };
  const now = Date.parse(mockJobs.server_time);
  assert.equal(deadline(running).label, "завершение");
  assert.equal(deadlinePassed(running, now), false);
  const withoutLimit = { ...running, last_run: null };
  assert.equal(deadlinePassed(withoutLimit, now), false);
  assert.equal(deadlinePassed(job("report-export"), now), true);
  assert.equal(deadlinePassed(job("snapshot-upload"), now), true);
});
