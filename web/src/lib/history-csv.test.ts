import assert from "node:assert/strict";
import { test } from "node:test";
import { historyCsv } from "./history-csv";
import { mockRuns } from "./mocks";

test("exports every page, preserves zero and quotes multiline text", async () => {
  const run = mockRuns[0];
  const progress: number[] = [];
  const file = await historyCsv(
    run.job_id,
    async (_, cursor, limit, options) => {
      assert.equal(limit, 100);
      assert.equal(options?.includeMedian, false);
      if (cursor === null)
        return {
          items: [{ ...run, exit_code: 0, message: 'a,"b"\nc' }],
          next_cursor: "next",
        };
      assert.equal(cursor, "next");
      return {
        items: [{ ...run, exit_code: null, message: " =1+1" }],
        next_cursor: null,
      };
    },
    (loaded) => progress.push(loaded),
  );
  assert.deepEqual(progress, [1, 2]);
  const [header, first, second, tail] = (await file.text()).split("\r\n");
  assert.equal(header.split(",").length, 13);
  assert.equal(first.split(",")[8], "0");
  assert.ok(first.endsWith('"a,""b""\nc"'));
  assert.equal(second.split(",")[8], "");
  assert.ok(second.endsWith(`"' =1+1"`));
  assert.equal(tail, "");
});

test("rejects incomplete exports", async () => {
  await assert.rejects(
    historyCsv("job", async (_, cursor) => {
      if (cursor === null) return { items: [mockRuns[0]], next_cursor: "next" };
      throw new Error("offline");
    }),
    /offline/,
  );
});
