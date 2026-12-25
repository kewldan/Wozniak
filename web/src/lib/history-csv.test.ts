import assert from "node:assert/strict";
import { test } from "node:test";
import { ApiError } from "./api-error";
import { historyCsv } from "./history-csv";
import { mockRuns } from "./mocks";

const run = mockRuns[0];
const lastPage = { items: [run], next_cursor: null };

test("exports every page for Russian Excel, keeps zero and guards formulas", async () => {
  const progress: number[] = [];
  const file = await historyCsv(run.job_id, {
    filters: { status: "failed", late: false, order: "oldest" },
    onProgress: (loaded) => progress.push(loaded),
    readPage: async (_, options) => {
      assert.equal(options?.limit, 100);
      assert.equal(options?.includeMedian, false);
      assert.equal(options?.status, "failed");
      assert.equal(options?.late, false);
      assert.equal(options?.order, "oldest");
      if (!options?.cursor)
        return {
          items: [{ ...run, exit_code: 0, message: 'a;"b"\nc' }],
          next_cursor: "next",
        };
      assert.equal(options.cursor, "next");
      return {
        items: [{ ...run, exit_code: null, message: " =1+1" }],
        next_cursor: null,
      };
    },
  });
  assert.deepEqual(progress, [1, 2]);
  const bytes = new Uint8Array(await file.arrayBuffer());
  assert.deepEqual([...bytes.slice(0, 3)], [0xef, 0xbb, 0xbf]);
  const [header, first, second, tail] = (await file.text()).split("\r\n");
  assert.equal(header.split(";").length, 13);
  assert.equal(first.split(";")[8], "0");
  assert.ok(first.endsWith('"a;""b""\nc"'));
  assert.equal(second.split(";")[8], "");
  assert.ok(second.endsWith(`"' =1+1"`));
  assert.equal(tail, "");
});

test("retries a page and gives up after three attempts", async () => {
  let calls = 0;
  await historyCsv("job", {
    retryDelay: 0,
    readPage: async () => {
      calls += 1;
      if (calls < 3) throw new ApiError(503);
      return lastPage;
    },
  });
  assert.equal(calls, 3);

  calls = 0;
  await assert.rejects(
    historyCsv("job", {
      retryDelay: 0,
      readPage: async () => {
        calls += 1;
        throw new Error("offline");
      },
    }),
    /offline/,
  );
  assert.equal(calls, 3);
});

test("does not repeat a rejected request and stops on abort", async () => {
  let calls = 0;
  const controller = new AbortController();
  await assert.rejects(
    historyCsv("job", {
      retryDelay: 0,
      readPage: async () => {
        calls += 1;
        throw new ApiError(400, "validation_failed");
      },
    }),
  );
  assert.equal(calls, 1);

  await assert.rejects(
    historyCsv("job", {
      signal: controller.signal,
      retryDelay: 60_000,
      readPage: async () => {
        calls += 1;
        setTimeout(() => controller.abort(), 0);
        throw new Error("offline");
      },
    }),
    { name: "AbortError" },
  );
  assert.equal(calls, 2);
});
