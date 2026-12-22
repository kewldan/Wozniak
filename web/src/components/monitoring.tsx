import { type ReactNode, useState } from "react";
import { Skeleton } from "@/components/loading-skeleton";
import { ApiError } from "@/lib/api-client";
import type { components } from "@/lib/api-types";

type RunStatus = components["schemas"]["RunStatus"];
type State = components["schemas"]["JobState"] | RunStatus;

export const statusAppearance: Record<State, { label: string }> = {
  pending: {
    label: "Ожидание",
  },
  running: {
    label: "Выполняется",
  },
  succeeded: {
    label: "Успешно",
  },
  failed: {
    label: "Ошибка",
  },
  finish_overdue: {
    label: "Просрочен финиш",
  },
  start_overdue: {
    label: "Просрочен старт",
  },
};

export function StatusBadge({ state }: { state: State }) {
  const { label } = statusAppearance[state];
  return (
    <span className="state" data-state={state}>
      <span key={state} className="state-label">
        {label}
      </span>
    </span>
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
          <span className="grid items-center">
            <span
              className={
                retrying
                  ? "invisible col-start-1 row-start-1"
                  : "col-start-1 row-start-1"
              }
            >
              Повторить
            </span>
            {retrying && (
              <span
                className="col-start-1 row-start-1"
                role="status"
                aria-label="Повтор запроса"
              >
                <Skeleton className="h-4 w-full bg-current/20" />
              </span>
            )}
          </span>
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
      className="text-muted-foreground mb-1 block text-xs font-medium lg:hidden"
    >
      {children}
    </span>
  );
}
