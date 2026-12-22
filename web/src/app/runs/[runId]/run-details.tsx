"use client";

import { ArrowLeft, ChevronRight } from "lucide-react";
import Link from "next/link";
import type { ReactNode } from "react";
import { CopyIdentifier } from "@/components/copy-identifier";
import { DetailSkeleton } from "@/components/loading-skeleton";
import { RunMetricsCharts } from "@/components/metric-charts";
import {
  PageMessage,
  RequestError,
  StatusBadge,
} from "@/components/monitoring";
import { Timestamp } from "@/components/timestamp";
import { useJobs, useRun } from "@/lib/api-hooks";
import type { components } from "@/lib/api-types";
import { formatDuration, formatRunDuration } from "@/lib/format-monitoring";

export function RunDetails({ runId }: { runId: string }) {
  const { data: run, error, isLoading, mutate } = useRun(runId);

  const { data: jobs } = useJobs();
  const now = jobs?.server_time;
  const job = jobs?.items.find((j) => j.id === run?.job_id);
  if (isLoading && !run && !error) return <DetailSkeleton kind="run" />;
  return (
    <div className="run-page space-y-5">
      {!run && error && (
        <RequestError
          error={error}
          notFound="Запуск не найден."
          retry={() => mutate()}
        />
      )}
      {run && (
        <div className="motion-enter space-y-5">
          <Link
            href={`/jobs/${encodeURIComponent(run.job_id)}`}
            className="text-link inline-flex items-center gap-1.5 text-sm hover:underline"
          >
            <ArrowLeft aria-hidden className="size-4" />К истории задачи
          </Link>
          <div className="detail-heading">
            <div>
              <h1>{job?.name ?? run.job_id}</h1>
              <p className="identifier">
                {run.started_at ? (
                  <Timestamp value={run.started_at} now={now} />
                ) : (
                  "Старт не получен"
                )}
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
          {error && (
            <RequestError
              error={error}
              notFound="Запуск не найден."
              retry={() => mutate()}
              stale={Boolean(run)}
            />
          )}
          {run.late && run.finished_at && (
            <PageMessage>
              Подтверждение завершения получено с опозданием.
            </PageMessage>
          )}

          <RunMetricsCharts runId={runId} parentFailed={!!error} />
          <div className="detail-grid">
            <section>
              <h2>Протокол запуска</h2>
              <table className="w-full table-fixed text-left text-sm">
                <thead className="text-muted-foreground">
                  <tr>
                    <th className="w-[36%] pr-3 pb-3">Время</th>
                    <th className="w-[22%] pr-3 pb-3">Событие</th>
                    <th className="pb-3">Детали</th>
                  </tr>
                </thead>
                <tbody>
                  <RunEvent title="Старт" event={run.start} now={now} />
                  <RunEvent title="Завершение" event={run.finish} now={now} />
                </tbody>
              </table>
              <p className="identifier mt-5">
                ID запуска · <CopyIdentifier value={runId} label="ID запуска" />
              </p>
            </section>
            <section>
              <h2>Параметры запуска</h2>
              <DetailList
                fields={{
                  Старт: <Timestamp value={run.started_at} now={now} />,
                  Завершение: <Timestamp value={run.finished_at} now={now} />,
                  "Срок завершения": (
                    <Timestamp value={run.finish_due_at} now={now} />
                  ),
                  Длительность: formatRunDuration(run),
                  "Код выхода": run.exit_code ?? "—",
                }}
              />
            </section>
          </div>
        </div>
      )}
    </div>
  );
}

function RunHost({ label, host }: { label: string; host: string | null }) {
  return (
    <dl className="min-w-0">
      <dt className="text-muted-foreground text-xs">{label}</dt>
      <dd className="mt-0.5 font-mono text-lg font-semibold wrap-anywhere">
        {host ? <CopyIdentifier value={host} label="имя машины" /> : "—"}
      </dd>
    </dl>
  );
}

function DetailList({ fields }: { fields: Record<string, ReactNode> }) {
  return (
    <dl className="fields">
      {Object.entries(fields).map(([label, value]) => (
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
  now,
}: {
  title: string;
  now?: string;
  event:
    | components["schemas"]["EventInfo"]
    | components["schemas"]["FinishEventInfo"]
    | null;
}) {
  return (
    <tr className="border-t align-top">
      <td className="py-4 pr-3 tabular-nums">
        <Timestamp value={event?.occurred_at} now={now} />
      </td>
      <th scope="row" className="py-4 pr-3 font-semibold wrap-anywhere">
        {title}
      </th>
      <td className="py-4 wrap-anywhere">
        {event ? (
          <>
            {event.host ?? "—"}
            {event.message && <p>{event.message}</p>}
            <details className="group mt-1">
              <summary className="text-link flex w-fit cursor-pointer list-none items-center gap-1 [&::-webkit-details-marker]:hidden">
                <ChevronRight
                  aria-hidden
                  className="size-4 shrink-0 transition-transform duration-200 group-open:rotate-90"
                />
                Подробнее
              </summary>
              <p>
                Получено сервером ·{" "}
                <Timestamp value={event.received_at} now={now} />
              </p>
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
