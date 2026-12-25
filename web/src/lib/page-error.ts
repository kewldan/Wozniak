/** A new release removes the old script files that an open tab still wants. */
export function isOutdatedPage(error: unknown) {
  return (
    error instanceof Error &&
    (error.name === "ChunkLoadError" ||
      /loading (css )?chunk|dynamically imported module/i.test(error.message))
  );
}

export function errorDigest(error: unknown) {
  return typeof error === "object" &&
    error !== null &&
    "digest" in error &&
    typeof error.digest === "string"
    ? error.digest
    : null;
}
