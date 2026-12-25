import { useSyncExternalStore } from "react";

const tickInterval = 5_000;

let offset = 0;
let fixed: number | null = null;
let current = 0;
let timer: ReturnType<typeof setInterval> | undefined;
const listeners = new Set<() => void>();

export function serverNow() {
  return fixed ?? Date.now() + offset;
}

function refresh() {
  current = serverNow();
  for (const listener of listeners) listener();
}

/** Keeps the difference between the server clock and this browser's clock. */
export function recordServerTime(
  serverTime: string,
  sentAt: number,
  receivedAt: number,
) {
  const server = Date.parse(serverTime);
  if (Number.isNaN(server)) return;
  const next = server - (sentAt + receivedAt) / 2;
  // Ignore network jitter, so that relative times do not flicker.
  if (Math.abs(next - offset) < 500) return;
  offset = next;
  refresh();
}

/** Mock data has a fixed "now", otherwise every mock job would be overdue. */
export function fixServerTime(serverTime: string) {
  const next = Date.parse(serverTime);
  if (fixed === next) return;
  fixed = next;
  refresh();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  if (listeners.size === 1) {
    current = serverNow();
    timer = setInterval(refresh, tickInterval);
  }
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0) clearInterval(timer);
  };
}

/** Server time in milliseconds; 0 while the page is prerendered. */
export function useServerNow() {
  return useSyncExternalStore(
    subscribe,
    () => current,
    () => 0,
  );
}
