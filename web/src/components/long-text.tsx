"use client";

import { useState } from "react";

const limit = 240;

/** Messages may take 1024 characters; the links below must stay in reach. */
export function LongText({ children }: { children: string }) {
  const [open, setOpen] = useState(false);
  if (children.length <= limit) return <p>{children}</p>;
  return (
    <div>
      <p>{open ? children : `${children.slice(0, limit).trimEnd()}…`}</p>
      <button
        type="button"
        aria-expanded={open}
        className="touch-target text-link font-semibold hover:underline"
        onClick={() => setOpen(!open)}
      >
        {open ? "Свернуть" : "Показать полностью"}
      </button>
    </div>
  );
}
