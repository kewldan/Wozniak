"use client";

import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { copyText } from "@/lib/copy-text";

export function CopyIdentifier({
  value,
  label,
}: {
  value: string;
  label: string;
}) {
  const [feedback, setFeedback] = useState<"copied" | "failed" | null>(null);
  const Icon = feedback === "copied" ? Check : Copy;

  return (
    <span>
      <button
        type="button"
        aria-label={`Скопировать ${label}: ${value}`}
        title={`Скопировать ${label}`}
        onClick={async () =>
          setFeedback((await copyText(value)) ? "copied" : "failed")
        }
        onBlur={() => setFeedback(null)}
        className="touch-target hover:text-link max-w-full gap-1.5 text-left wrap-anywhere transition-colors motion-reduce:transition-none"
      >
        <span className="min-w-0">{value}</span>
        <Icon
          key={feedback}
          aria-hidden
          className="copy-feedback-icon size-3 shrink-0"
        />
      </button>
      <span role="status">
        {feedback === "copied" && <span className="sr-only">Скопировано</span>}
        {feedback === "failed" && (
          <span className="block font-sans text-xs font-medium text-(--failure)">
            Не удалось скопировать. Выделите текст вручную.
          </span>
        )}
      </span>
    </span>
  );
}
