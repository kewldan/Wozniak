import { ApiError } from "./api-error";

const maxDelay = 10_000;

function isPersistent(error: unknown) {
  return (
    error instanceof ApiError &&
    error.status >= 400 &&
    error.status < 500 &&
    error.status !== 408
  );
}

/** Delay before the next automatic attempt; `attempt` starts at 1. */
export function retryDelay(
  error: unknown,
  attempt: number,
  random: () => number = Math.random,
) {
  if (isPersistent(error)) {
    const delay = 30_000 + random() * 30_000;
    const retryAfter = (error as ApiError).retryAfterMs ?? 0;
    return Math.max(delay, Math.min(retryAfter, 300_000));
  }
  const ceiling = Math.min(maxDelay, 1_000 * 2 ** Math.max(attempt, 1));
  return ceiling * (0.5 + random() * 0.5);
}

/** SWR stops interval polling while an error is cached, so this must go on. */
export function onErrorRetry(
  error: unknown,
  _key: string,
  _config: unknown,
  revalidate: (options: { retryCount: number }) => unknown,
  { retryCount }: { retryCount: number },
) {
  // A dead cursor never comes back: the page offers to start over instead.
  if (error instanceof ApiError && error.code === "invalid_cursor") return;
  setTimeout(() => revalidate({ retryCount }), retryDelay(error, retryCount));
}
