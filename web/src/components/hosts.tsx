"use client";

import { CopyIdentifier } from "@/components/copy-identifier";
import { HostMetrics } from "@/components/host-metrics";
import { Skeleton } from "@/components/loading-skeleton";
import { RequestError } from "@/components/monitoring";
import { Timestamp } from "@/components/timestamp";
import { useHosts } from "@/lib/api-hooks";
import type { components } from "@/lib/api-types";

type Host = components["schemas"]["Host"];
type HostState = components["schemas"]["HostState"];

const states: Record<
  HostState,
  { label: string; text: string; background: string }
> = {
  online: {
    label: "На связи",
    text: "text-emerald-800 dark:text-emerald-200",
    background: "bg-emerald-100/75 dark:bg-emerald-400/15",
  },
  agent_down: {
    label: "Агент не отвечает",
    text: "text-rose-800 dark:text-rose-200",
    background: "bg-rose-100/75 dark:bg-rose-400/15",
  },
  unreachable: {
    label: "Машина недоступна",
    text: "text-rose-800 dark:text-rose-200",
    background: "bg-rose-100/75 dark:bg-rose-400/15",
  },
  unknown: {
    label: "Нет данных",
    text: "text-slate-700 dark:text-slate-200",
    background: "bg-slate-100 dark:bg-slate-400/15",
  },
};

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

export function HostStateBadge({ state }: { state: HostState }) {
  const { label, text, background } = states[state];
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-medium whitespace-nowrap ${text} ${background}`}
    >
      <span
        aria-hidden="true"
        className="size-1.5 shrink-0 rounded-full bg-current"
      />
      {label}
    </span>
  );
}

function HostCard({ host, serverTime }: { host: Host; serverTime: string }) {
  return (
    <li className="host-card bg-card hover:border-ring/35 space-y-3 rounded-xl border p-4 transition-[border-color,box-shadow] duration-200 hover:shadow-sm motion-reduce:transition-none">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="font-mono text-sm font-semibold wrap-anywhere">
          <CopyIdentifier value={host.name} label="имя машины" />
        </span>
        <HostStateBadge state={host.state} />
      </div>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-[13px] max-[380px]:grid-cols-1">
        <dt className="text-muted-foreground">На связи</dt>
        <dd>
          {host.last_seen_at === null ? (
            "ни разу"
          ) : (
            <Timestamp value={host.last_seen_at} now={serverTime} />
          )}
        </dd>
        <dt className="text-muted-foreground">В этом состоянии</dt>
        <dd>
          <Timestamp value={host.state_since} now={serverTime} />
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
      <HostMetrics name={host.name} now={serverTime} />
    </li>
  );
}

export function HostsSection({ hideError = false }: { hideError?: boolean }) {
  const { data, error, mutate } = useHosts();

  if (error && !data && !hideError) {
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

  return (
    <section aria-labelledby="hosts-heading" className="motion-enter space-y-4">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 id="hosts-heading" className="text-xl font-semibold tracking-tight">
          Машины
        </h2>
        <p className="text-muted-foreground text-sm">
          Сервер опрашивает агент на каждой машине
        </p>
      </div>
      {error && !hideError && (
        <RequestError error={error} retry={() => mutate()} stale />
      )}
      <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {data.items.map((host) => (
          <HostCard key={host.name} host={host} serverTime={data.server_time} />
        ))}
      </ul>
    </section>
  );
}
