"use client";

import Link from "next/link";
import { RunMetricsCharts } from "@/components/metric-charts";
import {
  PageMessage,
  RequestError,
  StatusBadge,
} from "@/components/monitoring";
import { useJobs, useRun } from "@/lib/api-hooks";
import type { components } from "@/lib/api-types";
import {
  formatDuration,
  formatRunDuration,
  formatTime,
} from "@/lib/format-monitoring";

export function RunDetails({ runId }: { runId: string }) {
  const { data: run, error, isLoading, mutate } = useRun(runId);

  const job = useJobs().data?.items.find((j) => j.id === run?.job_id);
  return (
    <div className="run-page space-y-5">
      {run && (
        <Link
          href={`/jobs/${encodeURIComponent(run.job_id)}`}
          className="text-link text-sm hover:underline"
        >
          ← К истории задачи
        </Link>
      )}

      {run && (
        <div className="detail-heading">
          <div>
            <h1>{job?.name ?? run.job_id}</h1>
            <p className="identifier">
              {run.started_at
                ? `${formatTime(run.started_at)} UTC`
                : "Старт не получен"}
            </p>
            <div className="mt-4 flex flex-wrap gap-x-6 gap-y-3">
              {run.start_host &&
              run.finish_host &&
              run.start_host !== run.finish_host ? (
                <>
                  <RunHost label="Машина старта" host={run.start_host} />
                  <RunHost label="Машина завершения" host={run.finish_host} />
                </>
              ) : (
                <RunHost label="Машина" host={run.host} />
              )}
            </div>
          </div>
          <div>
            <StatusBadge state={run.status} />
            <p className="hint">
              {formatRunDuration(run)}
              {run.exit_code !== null && ` · код ${run.exit_code}`}
            </p>
          </div>
        </div>
      )}
      {isLoading && !error && (
        <PageMessage>Загрузка деталей запуска…</PageMessage>
      )}
      {error && (
        <RequestError
          error={error}
          notFound="Запуск не найден."
          retry={() => mutate()}
          stale={Boolean(run)}
        />
      )}
      {run && (
        <>
          {run.late && run.finished_at && (
            <PageMessage>
              Подтверждение завершения получено с опозданием.
            </PageMessage>
          )}

          <RunMetricsCharts runId={runId} parentFailed={!!error} />
          <div className="detail-grid">
            <section>
              <h2>Протокол запуска</h2>
              <table className="w-full text-left text-sm">
                <thead className="text-muted-foreground">
                  <tr>
                    <th className="pb-3">Время (UTC)</th>
                    <th className="pb-3">Событие</th>
                    <th className="pb-3">Детали</th>
                  </tr>
                </thead>
                <tbody>
                  <RunEvent title="Старт" event={run.start} />
                  <RunEvent title="Завершение" event={run.finish} />
                </tbody>
              </table>
              <p className="identifier mt-5">ID запуска · {runId}</p>
            </section>
            <section>
              <h2>Параметры запуска</h2>
              <DetailList
                fields={[
                  ["Старт (UTC)", formatTime(run.started_at)],
                  ["Завершение (UTC)", formatTime(run.finished_at)],
                  ["Срок завершения (UTC)", formatTime(run.finish_due_at)],
                  ["Длительность", formatRunDuration(run)],
                  ["Код выхода", run.exit_code ?? "—"],
                ]}
              />
            </section>
          </div>
        </>
      )}
    </div>
  );
}

function RunHost({ label, host }: { label: string; host: string | null }) {
  return (
    <dl className="min-w-0">
      <dt className="text-muted-foreground text-xs">{label}</dt>
      <dd className="mt-0.5 font-mono text-lg font-semibold wrap-anywhere">
        {host ?? "—"}
      </dd>
    </dl>
  );
}

function DetailList({ fields }: { fields: [string, string | number][] }) {
  return (
    <dl className="fields">
      {fields.map(([label, value]) => (
        <div key={label} className="min-w-0">
          <dt className="text-muted-foreground text-sm">{label}</dt>
          <dd className="font-medium wrap-anywhere tabular-nums">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

function RunEvent({
  title,
  event,
}: {
  title: string;
  event:
    | components["schemas"]["EventInfo"]
    | components["schemas"]["FinishEventInfo"]
    | null;
}) {
  return (
    <tr className="border-t align-top">
      <td className="py-4 pr-3 tabular-nums">
        {event ? formatTime(event.occurred_at) : "—"}
      </td>
      <th scope="row" className="py-4 pr-3 font-semibold">
        {title}
      </th>
      <td className="py-4">
        {event ? (
          <>
            {event.host ?? "—"}
            {event.message && <p>{event.message}</p>}
            <details className="mt-1">
              <summary className="text-link cursor-pointer">Подробнее</summary>
              <p>Получено сервером (UTC) · {formatTime(event.received_at)}</p>
              {"reported_duration_ms" in event && (
                <p>
                  Длительность по данным jobrun ·{" "}
                  {formatDuration(event.reported_duration_ms)}
                </p>
              )}
            </details>
          </>
        ) : (
          "Событие пока не получено"
        )}
      </td>
    </tr>
  );
}
