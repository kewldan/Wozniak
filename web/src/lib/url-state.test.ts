import assert from "node:assert/strict";
import { test } from "node:test";
import { formatRunRange, previousPage } from "./run-pages";
import {
  firstPage,
  parseHostView,
  parseJobView,
  parseRunView,
  patchQuery,
  resetJobView,
  resetRunView,
  sortPatch,
} from "./url-state";

const query = (text: string) => new URLSearchParams(text);

test("job view reads known values and ignores the rest", () => {
  assert.deepEqual(
    parseJobView(query("q=vm&state=failed&host=vm-01&sort=run&dir=asc")),
    {
      query: "vm",
      state: "failed",
      host: "vm-01",
      sort: { key: "run", desc: false },
    },
  );
  assert.deepEqual(parseJobView(query("state=toString&sort=x&dir=up")), {
    query: "",
    state: null,
    host: null,
    sort: { key: "state", desc: false },
  });
  assert.equal(parseJobView(query("sort=success"), ["name"]).sort.key, "state");
});

test("job view round-trips through the address", () => {
  for (const key of ["state", "name", "run", "duration"] as const)
    for (const desc of [true, false]) {
      const search = patchQuery("", sortPatch({ key, desc }));
      assert.deepEqual(parseJobView(query(search)).sort, { key, desc });
    }
  assert.equal(
    patchQuery("?q=a&state=failed&sort=run&machines=online", resetJobView),
    "?machines=online",
  );
  assert.equal(patchQuery("?q=a", { q: "" }), "");
});

test("machine view reads its own parameters", () => {
  assert.deepEqual(
    parseHostView(query("machines=problems&machines_sort=name")),
    {
      state: "problems",
      sort: "name",
    },
  );
  assert.deepEqual(parseHostView(query("machines=failed&machines_sort=x")), {
    state: null,
    sort: "state",
  });
});

test("run view reads filters, page size and page start", () => {
  assert.deepEqual(
    parseRunView(
      query("status=failed&late=false&order=oldest&size=50&cursor=c&from=51"),
    ),
    {
      filters: { status: "failed", late: false, order: "oldest" },
      size: 50,
      cursor: "c",
      from: 51,
    },
  );
  assert.deepEqual(
    parseRunView(query("status=pending&late=1&order=up&size=30&from=21")),
    {
      filters: { status: undefined, late: undefined, order: undefined },
      size: 20,
      cursor: null,
      from: 1,
    },
  );
});

test("a page start that cannot be right is dropped", () => {
  for (const from of ["", "&from=1", "&from=22", "&from=-19", "&from=x"])
    assert.equal(parseRunView(query(`cursor=c${from}`)).from, null);
});

test("changing the view returns to the first page", () => {
  const search = "?status=failed&size=50&cursor=c&from=51";
  assert.equal(
    patchQuery(search, { ...firstPage, late: "true" }),
    "?status=failed&size=50&late=true",
  );
  assert.equal(patchQuery(search, resetRunView), "?size=50");
});

test("range names the runs and the total only on the last page", () => {
  assert.equal(formatRunRange(21, 20, false), "Запуски 21–40");
  assert.equal(formatRunRange(41, 13, true), "Запуски 41–53 из 53");
  assert.equal(formatRunRange(41, 1, true), "Запуск 41 из 41");
  assert.equal(formatRunRange(1, 1, true), "Запуск 1 из 1");
  assert.equal(formatRunRange(null, 20, false), null);
  assert.equal(formatRunRange(1, 0, true), null);
});

test("previous page is offered only when its cursor is known", () => {
  assert.equal(previousPage(1, 20, {}), undefined);
  assert.equal(previousPage(null, 20, {}), undefined);
  assert.deepEqual(previousPage(21, 20, {}), { cursor: null, from: 1 });
  assert.deepEqual(previousPage(41, 20, { 21: "b" }), {
    cursor: "b",
    from: 21,
  });
  assert.equal(previousPage(41, 20, {}), undefined);
});
