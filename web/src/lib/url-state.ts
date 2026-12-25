import type { RunFilters } from "./api-client";
import { type HostState, type HostView, hostStates } from "./host-view";
import {
  type JobFilters,
  type JobSort,
  jobStates,
  runStatuses,
  type SortKey,
  sortKeys,
  startsDescending,
} from "./job-view";

/** Values from the address bar are untrusted: unknown ones are ignored. */
type Params = Pick<URLSearchParams, "get">;

function oneOf<Value extends string>(
  value: string | null,
  allowed: readonly Value[],
) {
  return allowed.find((item) => item === value) ?? null;
}

export type Patch = Record<string, string | null>;

/** Applies changes to a query string; `null` and "" remove a parameter. */
export function patchQuery(search: string, patch: Patch) {
  const params = new URLSearchParams(search);
  for (const [name, value] of Object.entries(patch)) {
    if (value) params.set(name, value);
    else params.delete(name);
  }
  const query = params.toString();
  return query ? `?${query}` : "";
}

export function parseJobView(
  params: Params,
  sorts: readonly SortKey[] = sortKeys,
): JobFilters & { sort: JobSort } {
  const key = oneOf(params.get("sort"), sorts) ?? "state";
  const dir = oneOf(params.get("dir"), ["asc", "desc"]);
  return {
    query: params.get("q") ?? "",
    state: oneOf(params.get("state"), ["problems", ...jobStates]),
    host: params.get("host") || null,
    sort: { key, desc: dir ? dir === "desc" : startsDescending(key) },
  };
}

export function sortPatch({ key, desc }: JobSort): Patch {
  return {
    sort: key === "state" ? null : key,
    dir: desc === startsDescending(key) ? null : desc ? "desc" : "asc",
  };
}

export const resetJobView: Patch = {
  q: null,
  state: null,
  host: null,
  sort: null,
  dir: null,
};

export function parseHostView(params: Params): HostView {
  return {
    state: oneOf(params.get("machines"), [
      "problems",
      ...(Object.keys(hostStates) as HostState[]),
    ]),
    sort: oneOf(params.get("machines_sort"), ["name"]) ?? "state",
  };
}

export const resetHostView: Patch = { machines: null, machines_sort: null };

export const pageSizes = [20, 50, 100] as const;

export function parseRunView(params: Params) {
  const late = oneOf(params.get("late"), ["true", "false"]);
  const filters: RunFilters = {
    status: oneOf(params.get("status"), runStatuses) ?? undefined,
    late: late ? late === "true" : undefined,
    order: oneOf(params.get("order"), ["oldest"]) ?? undefined,
  };
  const size =
    pageSizes.find((value) => String(value) === params.get("size")) ??
    pageSizes[0];
  const cursor = params.get("cursor") || null;
  const from = Number(params.get("from"));
  // Pages have equal sizes, so other starts cannot belong to a real page.
  const known = Number.isSafeInteger(from) && from > 1 && from % size === 1;
  return {
    filters,
    size,
    cursor,
    /** Number of the first run on the page; null if the link lost it. */
    from: cursor ? (known ? from : null) : 1,
  };
}

/** Cursors belong to one set of filters, so every change starts over. */
export const firstPage: Patch = { cursor: null, from: null };
export const resetRunView: Patch = {
  status: null,
  late: null,
  order: null,
  ...firstPage,
};
