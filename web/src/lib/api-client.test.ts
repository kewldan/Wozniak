import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { getJob, getJobRuns } from "./api-client";
import { ApiError, describeRequestError } from "./api-error";
import { onErrorRetry, retryDelay } from "./retry-policy";

const realFetch = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = realFetch;
});

function answer(status: number, body: string, headers = {}) {
  const urls: string[] = [];
  globalThis.fetch = (async (url: string) => {
    urls.push(url);
    return new Response(body, { status, headers });
  }) as unknown as typeof fetch;
  return urls;
}

const problem = { "Content-Type": "application/problem+json" };

test("404 keeps the problem code, 503 from a proxy has none", async () => {
  answer(404, '{"code":"not_found"}', problem);
  await assert.rejects(getJob("x"), { status: 404, code: "not_found" });
  answer(503, "<html>", { "Content-Type": "text/html", "Retry-After": "90" });
  await assert.rejects(getJob("x"), {
    status: 503,
    code: null,
    retryAfterMs: 90_000,
  });
});

test("history request carries filters, order and cursor", async () => {
  const urls = answer(200, "{}");
  await getJobRuns("a b", {
    status: "failed",
    late: false,
    order: "oldest",
    cursor: "c+1",
    limit: 50,
  });
  await getJobRuns("a", {});
  assert.deepEqual(urls, [
    "/api/v1/jobs/a%20b/runs?limit=50&status=failed&late=false&order=oldest&cursor=c%2B1",
    "/api/v1/jobs/a/runs?limit=20",
  ]);
});

test("outages are retried within ten seconds, with jitter", () => {
  for (const error of [new TypeError(), new ApiError(503), new ApiError(408)])
    for (const attempt of [1, 3, 50]) {
      assert.ok(retryDelay(error, attempt, () => 0) >= 1_000);
      assert.ok(retryDelay(error, attempt, () => 1) <= 10_000);
    }
  assert.notEqual(
    retryDelay(new ApiError(500), 5, () => 0),
    retryDelay(new ApiError(500), 5, () => 1),
  );
});

test("rejected requests are retried slowly and respect Retry-After", () => {
  for (const status of [400, 401, 403, 404, 429]) {
    assert.equal(
      retryDelay(new ApiError(status), 1, () => 0),
      30_000,
    );
    assert.equal(
      retryDelay(new ApiError(status), 9, () => 1),
      60_000,
    );
  }
  assert.equal(retryDelay(new ApiError(429, null, 120_000), 1), 120_000);
  assert.equal(retryDelay(new ApiError(429, null, 1e9), 1), 300_000);
});

test("an expired cursor is not retried", () => {
  const original = globalThis.setTimeout;
  let scheduled = 0;
  globalThis.setTimeout = (() => {
    scheduled += 1;
  }) as unknown as typeof setTimeout;
  try {
    const run = (error: unknown) =>
      onErrorRetry(error, "", {}, () => {}, { retryCount: 1 });
    run(new ApiError(400, "invalid_cursor"));
    assert.equal(scheduled, 0);
    run(new ApiError(503));
    assert.equal(scheduled, 1);
  } finally {
    globalThis.setTimeout = original;
  }
});

test("every kind of failure has its own message", () => {
  const timeout = new DOMException("", "TimeoutError");
  const errors = [
    ...[400, 401, 403, 404, 429, 500, 503].map((s) => new ApiError(s)),
    timeout,
    new TypeError("fetch failed"),
    new SyntaxError("<html>"),
    "?",
  ];
  const texts = errors.map(describeRequestError);
  assert.equal(new Set(texts.map((t) => t.title)).size, errors.length);
  assert.ok(texts.every((t) => t.hint));
  assert.equal(describeRequestError(new ApiError(401)).reload, true);
  assert.equal(
    describeRequestError(new ApiError(502)).title,
    describeRequestError(new ApiError(504)).title,
  );
});
