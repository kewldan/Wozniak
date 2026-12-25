"use client";

import { ChevronRight } from "lucide-react";
import dynamic from "next/dynamic";
import Link from "next/link";
import type { ReactNode } from "react";
import { BackLink } from "@/components/back-link";
import { CopyIdentifier } from "@/components/copy-identifier";
import { ChartSkeleton, DetailSkeleton } from "@/components/loading-skeleton";
import {
  Advice,
  PageMessage,
  RequestError,
  StatusBadge,
} from "@/components/monitoring";
import { StatusPage } from "@/components/status-page";
import { Timestamp } from "@/components/timestamp";
import { ApiError } from "@/lib/api-error";
import { backgroundInterval, useJobs, useRun } from "@/lib/api-hooks";
import type { components } from "@/lib/api-types";
import {
  formatDuration,
  formatExactDuration,
  formatRunDuration,
  runDuration,
} from "@/lib/format-monitoring";
import { advice } from "@/lib/job-view";
import { useDocumentTitle } from "@/lib/use-url-state";

const RunMetricsCharts = dynamic(
  () => import("@/components/metric-charts").then((m) => m.RunMetricsCharts),
  { ssr: false, loading: () => <ChartSkeleton label="Загрузка метрик" /> },
);

export function RunDetails({ runId }: { runId: string }) {
  const { data: run, error, isLoading, mutate, updatedAt } = useRun(runId);
  const { data: jobs } = useJobs(backgroundInterval);
  const job = jobs?.items.find((j) => j.id === run?.job_id);
  const missing = error instanceof ApiError && error.code === "not_found";
  const name = job?.name ?? run?.job_id;
  useDocumentTitle(missing ? "Запуск не найден" : name && `Запуск · ${name}`);

  if (isLoading && !run && !error) return <DetailSkeleton kind="run" />;
  if (missing) {
    return (
      <StatusPage
        code="404"
        title="Запуск не найден"
        role="alert"
        actions={
          <>
            <Link href="/" className="open-run">
              К списку задач
            </Link>
            <button
              type="button"
              className="touch-target text-link font-semibold hover:underline"
              onClick={() => mutate()}
            >
              Проверить ещё раз
            </button>
          </>
        }
      >
        <p>
          Сервер не знает запуска <code>{runId}</code>. Проверьте ссылку или
          найдите запуск в истории задачи.
        </p>
      </StatusPage>
    );
  }
  return (
    <div className="run-page space-y-5" data-stale={!!error || undefined}>
      {!run && error !== undefined && (
        <>
          <BackLink view="list" fallback="/">
            К задачам
          </BackLink>
          <RequestError error={error} retry={() => mutate()} heading="h1" />
        </>
      )}
      {run && (
        <div className="motion-enter space-y-5">
          <BackLink
            view={`job ${run.job_id}`}
            fallback={`/jobs/${encodeURIComponent(run.job_id)}`}
          >
            К истории задачи
          </BackLink>
          <div className="detail-heading">
            <div>
              <h1>{name}</h1>
              <p className="identifier">
                {run.started_at ? (
                  <Timestamp value={run.started_at} variant="full" />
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
          {error !== undefined && (
            <RequestError
              error={error}
              retry={() => mutate()}
              updatedAt={updatedAt}
              stale
            />
          )}
          <Advice>
            {advice(run.status, {
              jobId: run.job_id,
              host: run.host,
              code: run.exit_code,
            })}
          </Advice>
          {run.late && run.finished_at && (
            <PageMessage>
              Подтверждение завершения получено с опозданием.
            </PageMessage>
          )}

          <RunMetricsCharts
            runId={runId}
            finished={run.finished_at !== null}
            parentFailed={!!error}
          />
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
                  <RunEvent title="Старт" event={run.start} />
                  <RunEvent title="Завершение" event={run.finish} />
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
                  Старт: <Timestamp value={run.started_at} variant="full" />,
                  Завершение: (
                    <Timestamp value={run.finished_at} variant="full" />
                  ),
                  "Срок завершения": (
                    <Timestamp
                      value={run.finish_due_at}
                      variant="full"
                      future
                    />
                  ),
                  Длительность: formatExactDuration(runDuration(run)),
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
        <Timestamp value={event?.occurred_at} variant="full" />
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
              <summary className="touch-target text-link cursor-pointer list-none gap-1 [&::-webkit-details-marker]:hidden">
                <ChevronRight
                  aria-hidden
                  className="size-4 shrink-0 transition-transform duration-200 group-open:rotate-90 motion-reduce:transition-none"
                />
                Подробнее
              </summary>
              <p>
                Получено сервером ·{" "}
                <Timestamp value={event.received_at} variant="full" />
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
          "Событие не получено"
        )}
      </td>
    </tr>
  );
}
