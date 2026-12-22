"use client";

import { Check, Copy } from "lucide-react";
import { useState } from "react";

export function CopyIdentifier({
  value,
  label,
}: {
  value: string;
  label: string;
}) {
  const [feedback, setFeedback] = useState("");

  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setFeedback("Скопировано");
    } catch {
      setFeedback("Не удалось скопировать");
    }
  }

  return (
    <span>
      <button
        type="button"
        aria-label={`Скопировать ${label}: ${value}`}
        title={feedback || `Скопировать ${label}`}
        onClick={copy}
        onBlur={() => setFeedback("")}
        className="hover:text-link inline-flex max-w-full items-baseline gap-1.5 text-left wrap-anywhere transition-colors motion-reduce:transition-none"
      >
        <span className="min-w-0">{value}</span>
        {feedback === "Скопировано" ? (
          <Check
            aria-hidden
            className="copy-feedback-icon size-3 shrink-0 self-center"
          />
        ) : (
          <Copy
            aria-hidden
            className="copy-feedback-icon size-3 shrink-0 self-center"
          />
        )}
      </button>
      <span role="status" className="sr-only">
        {feedback}
      </span>
    </span>
  );
}
