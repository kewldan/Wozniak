"use client";

import { TriangleAlert } from "lucide-react";
import { type ReactNode, useState } from "react";
import { useTimePreferences } from "@/components/display-settings";
import { StatusPage } from "@/components/status-page";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { describeRequestError } from "@/lib/api-error";
import { formatClock, formatZone } from "@/lib/format-monitoring";
import { stateHint, stateLabel } from "@/lib/job-view";

export function StatusBadge({ state }: { state: string }) {
  const hint = stateHint(state);
  if (!hint) {
    return (
      <span className="state" data-state={state}>
        <span key={state} className="state-label">
          {stateLabel(state)}
        </span>
      </span>
    );
  }
  return (
    <Tooltip>
      <TooltipTrigger render={<span className="state" data-state={state} />}>
        <span key={state} className="state-label">
          {stateLabel(state)}
        </span>
      </TooltipTrigger>
      <TooltipContent>{hint}</TooltipContent>
    </Tooltip>
  );
}

export function isLateFinish(
  run: { late: boolean; finished_at: string | null } | null,
) {
  return Boolean(run?.late && run.finished_at !== null);
}

export function LateMark({ children }: { children: ReactNode }) {
  return <span className="late-mark text-xs">{children}</span>;
}

export function PageMessage({ children }: { children: ReactNode }) {
  return (
    <p
      role="status"
      className="bg-card text-muted-foreground rounded-xl border p-5"
    >
      {children}
    </p>
  );
}

export function Advice({ children }: { children: string | null }) {
  return children && <p className="advice">{children}</p>;
}

/**
 * Failed request. Without data it fills the place of the block; with data on
 * the page it is a banner that says how old they are.
 */
export function RequestError({
  error,
  retry,
  updatedAt,
  stale = false,
  heading = "h2",
}: {
  error: unknown;
  retry: () => unknown;
  updatedAt?: number;
  stale?: boolean;
  heading?: "h1" | "h2";
}) {
  const [retrying, setRetrying] = useState(false);
  const { timeZone } = useTimePreferences();
  const { title, hint, reload } = describeRequestError(error);

  async function retryRequest() {
    setRetrying(true);
    try {
      await retry();
    } catch {
      // The hook keeps the new error, and this block shows it.
    } finally {
      setRetrying(false);
    }
  }

  const actions = (
    <>
      <Button
        type="button"
        variant="outline"
        aria-disabled={retrying}
        onClick={retrying ? undefined : retryRequest}
      >
        {retrying ? "Повторяем…" : "Повторить"}
      </Button>
      {reload && (
        <Button type="button" onClick={() => window.location.reload()}>
          Обновить страницу
        </Button>
      )}
    </>
  );

  if (!stale) {
    return (
      <StatusPage
        title={title}
        heading={heading}
        role="alert"
        actions={actions}
      >
        <p>{hint}</p>
      </StatusPage>
    );
  }

  const time = updatedAt ? new Date(updatedAt) : null;
  return (
    <div role="alert" className="stale-banner">
      <TriangleAlert aria-hidden="true" className="size-5 shrink-0" />
      <div className="min-w-0 flex-1">
        <p className="font-semibold">
          {title}.{" "}
          {time
            ? `На экране данные на ${formatClock(time, timeZone)} ${formatZone(time, timeZone)}.`
            : "На экране последние полученные данные."}
        </p>
        <p className="text-muted-foreground text-sm">{hint}</p>
      </div>
      <div className="flex flex-wrap gap-2">{actions}</div>
    </div>
  );
}

export function MobileColumnLabel({ children }: { children: ReactNode }) {
  return (
    <span aria-hidden="true" className="column-label">
      {children}
    </span>
  );
}
