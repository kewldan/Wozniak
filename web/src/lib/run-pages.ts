/** "Запуски 21–40", on the last page "Запуски 41–53 из 53". */
export function formatRunRange(
  from: number | null,
  count: number,
  isLast: boolean,
) {
  if (from === null || count === 0) return null;
  const to = from + count - 1;
  const range = count === 1 ? `Запуск ${from}` : `Запуски ${from}–${to}`;
  return isLast ? `${range} из ${to}` : range;
}

/** Cursors of the pages already visited, by the number of their first run. */
export type KnownPages = Record<number, string>;

/** `undefined` when the previous page is unknown, as after a shared link. */
export function previousPage(
  from: number | null,
  size: number,
  known: KnownPages,
): { cursor: string | null; from: number } | undefined {
  if (from === null || from <= 1) return undefined;
  const previous = from - size;
  if (previous === 1) return { cursor: null, from: 1 };
  const cursor = known[previous];
  return cursor ? { cursor, from: previous } : undefined;
}
