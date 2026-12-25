"use client";

import { useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { type Patch, patchQuery } from "./url-state";

export function useUrlState() {
  const params = useSearchParams();
  const update = useCallback((patch: Patch, history?: "push") => {
    const { pathname, search, hash } = window.location;
    const next = patchQuery(search, patch);
    if (next === search) return;
    const url = `${pathname}${next}${hash}`;
    if (history === "push") window.history.pushState(null, "", url);
    else window.history.replaceState(null, "", url);
  }, []);
  return [params, update] as const;
}

/**
 * The router applies query changes in a transition. A text field needs its
 * value at once, so it keeps a draft and follows the address from outside.
 */
export function useUrlText(value: string, onChange: (value: string) => void) {
  const [draft, setDraft] = useState(value);
  const written = useRef(value);
  useEffect(() => {
    if (value === written.current) return;
    written.current = value;
    setDraft(value);
  }, [value]);
  return [
    draft,
    (next: string) => {
      written.current = next;
      setDraft(next);
      onChange(next);
    },
  ] as const;
}

const storagePrefix = "wozniak-return:";

/** Remembers the address with its filters for the "back" links. */
export function useRememberView(name: string) {
  const query = useSearchParams().toString();
  useEffect(() => {
    try {
      sessionStorage.setItem(
        storagePrefix + name,
        window.location.pathname + (query && `?${query}`),
      );
    } catch {
      // Storage can be off; the link then leads to the page without filters.
    }
  }, [name, query]);
}

export function useReturnHref(name: string, fallback: string) {
  const [href, setHref] = useState(fallback);
  useEffect(() => {
    try {
      const stored = sessionStorage.getItem(storagePrefix + name);
      if (stored?.startsWith("/") && !stored.startsWith("//")) setHref(stored);
    } catch {
      setHref(fallback);
    }
  }, [name, fallback]);
  return href;
}

export function useDocumentTitle(title: string | undefined) {
  useEffect(() => {
    if (title) document.title = `${title} | Wozniak`;
  }, [title]);
}
