"use client";

import { ArrowLeft } from "lucide-react";
import Link from "next/link";
import { useReturnHref } from "@/lib/use-url-state";

/** Leads back with the filters the visitor had there. */
export function BackLink({
  view,
  fallback,
  children,
}: {
  view: string;
  fallback: string;
  children: string;
}) {
  return (
    <Link
      href={useReturnHref(view, fallback)}
      className="touch-target text-link gap-1.5 text-sm font-semibold hover:underline"
    >
      <ArrowLeft aria-hidden className="size-4" />
      {children}
    </Link>
  );
}
