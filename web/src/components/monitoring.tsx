import { type ReactNode, useState } from "react";
import { ApiError } from "@/lib/api-client";
import type { components } from "@/lib/api-types";

type RunStatus = components["schemas"]["RunStatus"];
type State = components["schemas"]["JobState"] | RunStatus;

const statuses: Record<
  State,
  { label: string; text: string; background: string }
> = {
  pending: {
    label: "Ожидает запуска",
    text: "text-slate-700 dark:text-slate-200",
    background: "bg-slate-100 dark:bg-slate-400/15",
  },
  running: {
    label: "Выполняется",
    text: "text-blue-800 dark:text-blue-200",
    background: "bg-blue-100/75 dark:bg-blue-400/15",
  },
  succeeded: {
    label: "Успешно",
    text: "text-emerald-800 dark:text-emerald-200",
    background: "bg-emerald-100/75 dark:bg-emerald-400/15",
  },
  failed: {
    label: "Ошибка",
    text: "text-rose-800 dark:text-rose-200",
    background: "bg-rose-100/75 dark:bg-rose-400/15",
  },
  finish_overdue: {
    label: "Нет подтверждения завершения в срок",
    text: "text-amber-900 dark:text-amber-200",
    background: "bg-amber-100/75 dark:bg-amber-400/15",
  },
  start_overdue: {
    label: "Нет ожидаемого запуска",
    text: "text-amber-900 dark:text-amber-200",
    background: "bg-amber-100/75 dark:bg-amber-400/15",
  },
};

export function StatusBadge({ state }: { state: State }) {
  const { label, text, background } = statuses[state];
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-medium ${text} ${background}`}
    >
      <span
        aria-hidden="true"
        className="size-1.5 shrink-0 rounded-full bg-current"
      />
      {label}
    </span>
  );
}

export function RunStatusText({ state }: { state: RunStatus }) {
  const { label, text } = statuses[state];
  return <span className={`font-medium ${text}`}>{label}</span>;
}

export function isLateFinish(
  run: { late: boolean; finished_at: string | null } | null,
) {
  return Boolean(run?.late && run.finished_at !== null);
}

export function LateMark({ children }: { children: ReactNode }) {
  return (
    <span className="text-xs text-amber-900 dark:text-amber-200">
      {children}
    </span>
  );
}

export function PageMessage({
  children,
  role = "status",
}: {
  children: ReactNode;
  role?: "status" | "alert";
}) {
  return (
    <p
      role={role}
      className="bg-card text-muted-foreground rounded-xl border p-5"
    >
      {children}
    </p>
  );
}

export function RequestError({
  error,
  notFound,
  retry,
  stale = false,
}: {
  error: unknown;
  notFound?: string;
  retry: () => Promise<unknown>;
  stale?: boolean;
}) {
  const [retrying, setRetrying] = useState(false);
  const missing =
    error instanceof ApiError && error.code === "not_found" && notFound;

  async function retryRequest() {
    setRetrying(true);
    try {
      await retry();
    } finally {
      setRetrying(false);
    }
  }

  return (
    <PageMessage role="alert">
      <span className="font-medium">
        {missing || requestErrorMessage(error)}
      </span>
      {stale && " Показаны последние загруженные данные."}{" "}
      {!missing && (
        <button
          type="button"
          className="text-link min-h-9 px-1 font-medium underline underline-offset-4 disabled:opacity-65"
          disabled={retrying}
          onClick={retryRequest}
        >
          {retrying ? "Проверяем…" : "Повторить"}
        </button>
      )}
    </PageMessage>
  );
}

function requestErrorMessage(error: unknown) {
  if (error instanceof Error && error.name === "TimeoutError") {
    return "Сервер API не ответил вовремя.";
  }
  if (
    error instanceof TypeError ||
    (error instanceof ApiError && error.status >= 500)
  ) {
    return "Сервер API недоступен.";
  }
  return "Не удалось загрузить данные.";
}

export function MobileColumnLabel({ children }: { children: ReactNode }) {
  return (
    <span
      aria-hidden="true"
      className="text-muted-foreground mb-1 block text-xs font-medium md:hidden"
    >
      {children}
    </span>
  );
}
