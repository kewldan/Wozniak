"use client";

import Link from "next/link";
import { useState } from "react";
import { JobTrendCharts } from "@/components/metric-charts";
import {
  isLateFinish,
  LateMark,
  MobileColumnLabel,
  PageMessage,
  RequestError,
  StatusBadge,
} from "@/components/monitoring";
import { Button } from "@/components/ui/button";
import { ApiError } from "@/lib/api-client";
import { useJob, useJobRuns } from "@/lib/api-hooks";
import {
  formatEndTime,
  formatInterval,
  formatRunDuration,
  formatTime,
} from "@/lib/format-monitoring";
import { historyCsv } from "@/lib/history-csv";

export function JobDetails({ jobId }: { jobId: string }) {
  const { data: job, error, isLoading, mutate } = useJob(jobId);
  return (
    <article className="run-page space-y-7">
      <Link href="/" className="text-link text-sm font-semibold">
        ← К задачам
      </Link>
      {isLoading && !error && <PageMessage>Загрузка задачи…</PageMessage>}
      {error && (
        <RequestError
          error={error}
          notFound="Задача не найдена."
          retry={() => mutate()}
          stale={!!job}
        />
      )}
      {job && (
        <>
          <div className="detail-heading">
            <div>
              <h1>{job.name}</h1>
              <p className="identifier">{job.id}</p>
            </div>
            <div>
              <StatusBadge state={job.state} />
              <p className="hint">
                Старт не позже {formatTime(job.next_start_due_at)} UTC
              </p>
              {isLateFinish(job.last_run) && (
                <LateMark>Последний запуск завершён с опозданием</LateMark>
              )}
            </div>
          </div>
          <JobTrendCharts jobId={jobId} parentFailed={!!error} />
          <section className="space-y-3">
            <h2>Параметры задачи</h2>
            <dl className="job-settings">
              <div>
                <dt>Интервал запуска</dt>
                <dd>{formatInterval(job.settings.start_interval_seconds)}</dd>
              </div>
              <div>
                <dt>Допустимая длительность</dt>
                <dd>{formatInterval(job.settings.max_duration_seconds)}</dd>
              </div>
              <div>
                <dt>Запас на старт</dt>
                <dd>{formatInterval(job.settings.start_grace_seconds)}</dd>
              </div>
              <div>
                <dt>Запас на завершение</dt>
                <dd>
                  {job.settings.finish_grace_seconds == null
                    ? "—"
                    : formatInterval(job.settings.finish_grace_seconds)}
                </dd>
              </div>
            </dl>
          </section>
          <RunHistory jobId={jobId} hasJobError={!!error} />
        </>
      )}
    </article>
  );
}

function RunHistory({
  jobId,
  hasJobError,
}: {
  jobId: string;
  hasJobError: boolean;
}) {
  const [cursors, setCursors] = useState<string[]>([]);
  const cursor = cursors.at(-1) ?? null;
  const { data, error, isLoading, mutate } = useJobRuns(jobId, cursor);
  const nextCursor = isLoading || error ? null : data?.next_cursor;
  const staleCursor =
    error instanceof ApiError && error.code === "invalid_cursor";

  return (
    <section className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2>История запусков</h2>
        {data && data.items.length > 0 && <ExportHistory jobId={jobId} />}
      </div>
      {isLoading && !error && <PageMessage>Загрузка истории…</PageMessage>}
      {error && !hasJobError && (
        <RequestError
          error={error}
          notFound="История запусков не найдена."
          retry={async () => {
            if (staleCursor) {
              setCursors([]);
              return;
            }
            await mutate();
          }}
          stale={Boolean(data?.items.length)}
        />
      )}
      {!error && data && data.items.length === 0 && (
        <PageMessage>У этой задачи пока нет запусков.</PageMessage>
      )}
      {data && data.items.length > 0 && (
        <div className="history">
          <table
            role="table"
            className="responsive-table w-full text-left text-sm"
          >
            <thead
              role="rowgroup"
              className="text-muted-foreground sr-only border-b lg:not-sr-only"
            >
              <tr role="row">
                <th
                  role="columnheader"
                  scope="col"
                  className="px-2 py-3 font-medium"
                >
                  Старт (UTC)
                </th>
                <th
                  role="columnheader"
                  scope="col"
                  className="px-2 py-3 font-medium"
                >
                  Результат
                </th>
                <th
                  role="columnheader"
                  scope="col"
                  className="px-2 py-3 font-medium"
                >
                  Завершение (UTC)
                </th>
                <th
                  role="columnheader"
                  scope="col"
                  className="px-2 py-3 font-medium"
                >
                  Длительность
                </th>
                <th
                  role="columnheader"
                  scope="col"
                  className="px-2 py-3 font-medium"
                >
                  Код выхода
                </th>
                <th
                  role="columnheader"
                  scope="col"
                  className="px-2 py-3 font-medium"
                >
                  Машина
                </th>
                <th
                  role="columnheader"
                  scope="col"
                  className="px-2 py-3 font-medium"
                >
                  Пояснение
                </th>
              </tr>
            </thead>
            <tbody role="rowgroup" className="divide-border divide-y">
              {data.items.map((run) => (
                <tr role="row" key={run.run_id} className="hover:bg-muted/60">
                  <th
                    role="rowheader"
                    scope="row"
                    className="px-2 py-4 text-left"
                  >
                    <MobileColumnLabel>Старт (UTC)</MobileColumnLabel>
                    <Link
                      href={`/runs/${encodeURIComponent(run.run_id)}`}
                      className="text-link block font-semibold tabular-nums hover:underline"
                    >
                      {run.started_at
                        ? formatTime(run.started_at)
                        : "Старт не получен"}
                    </Link>
                  </th>
                  <td role="cell" className="px-2 py-4">
                    <MobileColumnLabel>Результат</MobileColumnLabel>
                    <StatusBadge state={run.status} />
                    {isLateFinish(run) && (
                      <div className="mt-1">
                        <LateMark>Завершено с опозданием</LateMark>
                      </div>
                    )}
                  </td>
                  <td role="cell" className="px-2 py-4 tabular-nums">
                    <MobileColumnLabel>Завершение (UTC)</MobileColumnLabel>
                    <time
                      dateTime={run.finished_at ?? undefined}
                      title={formatTime(run.finished_at)}
                    >
                      {formatEndTime(run.started_at, run.finished_at)}
                    </time>
                  </td>
                  <td role="cell" className="px-2 py-4 tabular-nums">
                    <MobileColumnLabel>Длительность</MobileColumnLabel>
                    {formatRunDuration(run)}
                    {run.duration_ms !== null &&
                      data.median_duration_ms !== undefined &&
                      data.median_duration_ms > 0 &&
                      run.duration_ms >= 3 * data.median_duration_ms && (
                        <div
                          className="mt-1"
                          title="Длительность не менее чем втрое превышает медиану задания"
                        >
                          <LateMark>Аномально долго</LateMark>
                        </div>
                      )}
                  </td>
                  <td role="cell" className="px-2 py-4 tabular-nums">
                    <MobileColumnLabel>Код выхода</MobileColumnLabel>
                    {run.exit_code ?? "—"}
                  </td>
                  <td role="cell" className="px-2 py-4 wrap-anywhere">
                    <MobileColumnLabel>Машина</MobileColumnLabel>
                    {run.host ?? "—"}
                  </td>
                  <td
                    role="cell"
                    data-full-width
                    className="text-muted-foreground px-2 py-4 wrap-anywhere"
                  >
                    <MobileColumnLabel>Пояснение</MobileColumnLabel>
                    {run.message || "—"}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {(cursor !== null || nextCursor) && (
        <nav
          aria-label="Страницы истории"
          className="flex flex-wrap items-center gap-2"
        >
          <Button
            type="button"
            variant="outline"
            disabled={cursor === null}
            onClick={() => setCursors((current) => current.slice(0, -1))}
          >
            Назад
          </Button>
          <span className="text-muted-foreground px-1 text-sm">
            Страница {cursors.length + 1}
          </span>
          <Button
            type="button"
            variant="outline"
            disabled={!nextCursor}
            onClick={() =>
              nextCursor && setCursors((current) => [...current, nextCursor])
            }
          >
            Дальше
          </Button>
        </nav>
      )}
    </section>
  );
}

function ExportHistory({ jobId }: { jobId: string }) {
  const [state, setState] = useState<"idle" | "loading" | "error">("idle");
  async function download() {
    setState("loading");
    try {
      const file = await historyCsv(jobId);
      const link = document.createElement("a");
      link.href = URL.createObjectURL(file);
      link.download = `runs-${jobId}.csv`;
      setTimeout(() => URL.revokeObjectURL(link.href), 30000);
      link.click();
      setState("idle");
    } catch {
      setState("error");
    }
  }
  return (
    <div>
      <Button
        type="button"
        variant="outline"
        disabled={state === "loading"}
        onClick={download}
      >
        {state === "loading" ? "Готовим CSV…" : "Скачать всю историю (CSV)"}
      </Button>
      {state === "error" && (
        <p role="alert" className="text-destructive text-sm">
          Не удалось скачать историю. Повторите попытку.
        </p>
      )}
    </div>
  );
}
