"use client";

import dynamic from "next/dynamic";
import { CopyIdentifier } from "@/components/copy-identifier";
import { FilterSelect, ResetButton } from "@/components/filter-controls";
import { Skeleton } from "@/components/loading-skeleton";
import { PageMessage, RequestError } from "@/components/monitoring";
import { Timestamp } from "@/components/timestamp";
import { useHosts } from "@/lib/api-hooks";
import {
  type Host,
  hostStateLabel,
  hostStates,
  viewHosts,
} from "@/lib/host-view";
import { parseHostView, resetHostView } from "@/lib/url-state";
import { useUrlState } from "@/lib/use-url-state";

const HostMetrics = dynamic(
  () => import("@/components/host-metrics").then((m) => m.HostMetrics),
  { ssr: false, loading: () => <Skeleton className="h-16 w-full" /> },
);

const problem =
  "bg-rose-100/75 text-rose-800 dark:bg-rose-400/15 dark:text-rose-200";
const badges: Record<string, string> = {
  online:
    "bg-emerald-100/75 text-emerald-800 dark:bg-emerald-400/15 dark:text-emerald-200",
  agent_down: problem,
  unreachable: problem,
};
const neutralBadge =
  "bg-slate-100 text-slate-700 dark:bg-slate-400/15 dark:text-slate-200";

/** Fewer machines fit on a screen or two and need no filter. */
const manyHosts = 7;

const errors: [RegExp, (match: RegExpMatchArray) => string][] = [
  [/^connection refused$/, () => "соединение отклонено"],
  [/^connection reset$/, () => "соединение сброшено"],
  [/^name not resolved$/, () => "имя машины не найдено в DNS"],
  [/^no route to host$/, () => "нет маршрута до машины"],
  [/^no answer within (.+) s$/, ([, s]) => `нет ответа за ${s} с`],
  [/^network error$/, () => "ошибка сети"],
  [/^agent rejected the token$/, () => "агент не принял токен"],
  [/^agent answered HTTP (\d+)$/, ([, code]) => `агент ответил HTTP ${code}`],
  [/^agent sent an invalid answer$/, () => "агент прислал неверный ответ"],
];

function describeError(error: string) {
  for (const [pattern, describe] of errors) {
    const match = error.match(pattern);
    if (match) {
      return describe(match);
    }
  }
  return error;
}

function HostStateBadge({ state }: { state: string }) {
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-medium whitespace-nowrap ${badges[state] ?? neutralBadge}`}
    >
      <span
        aria-hidden="true"
        className="size-1.5 shrink-0 rounded-full bg-current"
      />
      {hostStateLabel(state)}
    </span>
  );
}

function HostCard({ host }: { host: Host }) {
  return (
    <li className="host-card bg-card hover:border-ring/35 space-y-3 rounded-xl border p-4 transition-[border-color,box-shadow] duration-200 hover:shadow-sm motion-reduce:transition-none">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="font-mono text-sm font-semibold wrap-anywhere">
          <CopyIdentifier value={host.name} label="имя машины" />
        </span>
        <HostStateBadge state={host.state} />
      </div>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-[13px] max-[380px]:grid-cols-1">
        <dt className="text-muted-foreground">Последний ответ</dt>
        <dd>
          {host.last_seen_at === null ? (
            "ни разу"
          ) : (
            <Timestamp value={host.last_seen_at} variant="age" />
          )}
        </dd>
        <dt className="text-muted-foreground">В этом состоянии</dt>
        <dd>
          <Timestamp value={host.state_since} variant="age" />
        </dd>
        <dt className="text-muted-foreground">Агент</dt>
        <dd className="font-mono text-xs leading-5">
          {host.agent_version ?? "—"}
        </dd>
        {host.error !== null && (
          <>
            <dt className="text-muted-foreground">Последний опрос</dt>
            <dd className="text-rose-800 dark:text-rose-200">
              {describeError(host.error)}
            </dd>
          </>
        )}
      </dl>
      <HostMetrics name={host.name} />
    </li>
  );
}

export function HostsSection({ hideError = false }: { hideError?: boolean }) {
  const { data, error, mutate, updatedAt } = useHosts();
  const [params, update] = useUrlState();
  const view = parseHostView(params);

  if (error !== undefined && !data && !hideError) {
    return (
      <section aria-labelledby="hosts-heading" className="space-y-4">
        <h2 id="hosts-heading" className="text-xl font-semibold tracking-tight">
          Машины
        </h2>
        <RequestError error={error} retry={() => mutate()} />
      </section>
    );
  }

  if (!data && !error) {
    return (
      <div role="status" aria-label="Загрузка машин" className="space-y-4">
        <Skeleton className="h-6 w-24" />
        <Skeleton className="h-44 w-full md:w-1/2 xl:w-1/3" />
      </div>
    );
  }
  if (!data || data.items.length === 0) {
    return null;
  }

  const filtered = view.state !== null || view.sort !== "state";
  const shown = viewHosts(data.items, view);
  return (
    <section
      aria-labelledby="hosts-heading"
      className="motion-enter space-y-4"
      data-stale={!!error || undefined}
    >
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 id="hosts-heading" className="text-xl font-semibold tracking-tight">
          Машины
        </h2>
        <p className="text-muted-foreground text-sm">
          Сервер опрашивает агент на каждой машине
        </p>
      </div>
      {error !== undefined && !hideError && (
        <RequestError
          error={error}
          retry={() => mutate()}
          updatedAt={updatedAt}
          stale
        />
      )}
      {(data.items.length >= manyHosts || filtered) && (
        <>
          <div className="filter-bar">
            <FilterSelect
              label="Связь"
              value={view.state ?? "all"}
              options={[
                { value: "all", label: "Любая" },
                { value: "problems", label: "Есть проблемы" },
                ...Object.entries(hostStates).map(([value, label]) => ({
                  value,
                  label,
                })),
              ]}
              onChange={(state) =>
                update({ machines: state === "all" ? null : state })
              }
            />
            <FilterSelect
              label="Сортировка"
              value={view.sort}
              options={[
                { value: "state", label: "Сначала проблемы" },
                { value: "name", label: "По имени" },
              ]}
              onChange={(sort) =>
                update({ machines_sort: sort === "state" ? null : sort })
              }
            />
            {filtered && <ResetButton onClick={() => update(resetHostView)} />}
          </div>
          <p className="hint" role="status">
            Показано {shown.length} из {data.items.length}
          </p>
        </>
      )}
      {shown.length === 0 ? (
        <PageMessage>Нет машин в этом состоянии.</PageMessage>
      ) : (
        <ul className="grid items-start gap-4 md:grid-cols-2 xl:grid-cols-3">
          {shown.map((host) => (
            <HostCard key={host.name} host={host} />
          ))}
        </ul>
      )}
    </section>
  );
}
