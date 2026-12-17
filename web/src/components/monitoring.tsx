import {
  AlarmClock,
  CircleCheck,
  CircleDashed,
  CircleX,
  Clock3,
  type LucideIcon,
  TriangleAlert,
} from "lucide-react";
import { type ReactNode, useState } from "react";
import { ApiError } from "@/lib/api-client";
import type { components } from "@/lib/api-types";

type RunStatus = components["schemas"]["RunStatus"];
type State = components["schemas"]["JobState"] | RunStatus;

export const statusAppearance: Record<
  State,
  { label: string; icon: LucideIcon }
> = {
  pending: {
    label: "Ожидает запуска",
    icon: Clock3,
  },
  running: {
    label: "Выполняется",
    icon: CircleDashed,
  },
  succeeded: {
    label: "Успешно",
    icon: CircleCheck,
  },
  failed: {
    label: "Ошибка",
    icon: CircleX,
  },
  finish_overdue: {
    label: "Нет подтверждения завершения в срок",
    icon: TriangleAlert,
  },
  start_overdue: {
    label: "Нет ожидаемого запуска",
    icon: AlarmClock,
  },
};

export function StatusBadge({ state }: { state: State }) {
  const { label, icon: Icon } = statusAppearance[state];
  return (
    <span className="state">
      <Icon aria-hidden="true" />
      {label}
    </span>
  );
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
