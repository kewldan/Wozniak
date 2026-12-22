"use client";

import { ArrowLeft, Download, LoaderCircle } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { CopyIdentifier } from "@/components/copy-identifier";
import { DetailSkeleton, RowsSkeleton } from "@/components/loading-skeleton";
import { JobTrendCharts } from "@/components/metric-charts";
import {
  isLateFinish,
  LateMark,
  MobileColumnLabel,
  PageMessage,
  RequestError,
  StatusBadge,
} from "@/components/monitoring";
import { Timestamp } from "@/components/timestamp";
import { Button } from "@/components/ui/button";
import { ApiError } from "@/lib/api-client";
import { useJob, useJobRuns, useJobs } from "@/lib/api-hooks";
import { formatInterval, formatRunDuration } from "@/lib/format-monitoring";
import { historyCsv } from "@/lib/history-csv";

export function JobDetails({ jobId }: { jobId: string }) {
  const { data: job, error, isLoading, mutate } = useJob(jobId);
  const now = useJobs().data?.server_time;
  return (
    <article className="run-page space-y-7">
      <Link
        href="/"
        className="text-link inline-flex items-center gap-1.5 text-sm font-semibold hover:underline"
      >
        <ArrowLeft aria-hidden className="size-4" />К задачам
      </Link>
      {isLoading && !job && !error && (
        <DetailSkeleton kind="job" showBack={false} />
      )}
      {error && (
        <RequestError
          error={error}
          notFound="Задача не найдена."
          retry={() => mutate()}
          stale={!!job}
        />
      )}
      {job && (
        <div className="motion-enter space-y-7">
          <div className="detail-heading">
            <div>
              <h1>{job.name}</h1>
              <p className="identifier">
                <CopyIdentifier value={job.id} label="ID задачи" />
              </p>
            </div>
            <div>
              <StatusBadge state={job.state} />
              <p className="hint">
                Старт не позже ·{" "}
                <Timestamp value={job.next_start_due_at} now={now} />
              </p>
              {isLateFinish(job.last_run) && (
                <LateMark>Последний запуск завершён с опозданием</LateMark>
              )}
            </div>
          </div>
          <JobTrendCharts jobId={jobId} parentFailed={!!error} now={now} />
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
          <RunHistory jobId={jobId} hasJobError={!!error} now={now} />
        </div>
      )}
    </article>
  );
}

function RunHistory({
  jobId,
  hasJobError,
  now,
}: {
  jobId: string;
  hasJobError: boolean;
  now?: string;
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
      {isLoading && !error && (
        <RowsSkeleton label="Загрузка истории запусков" />
      )}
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
      {!error && !isLoading && data && data.items.length === 0 && (
        <PageMessage>У этой задачи пока нет запусков.</PageMessage>
      )}
      {(!isLoading || error) && data && data.items.length > 0 && (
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
                  Старт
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
                  Завершение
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
              {data.items.map((run, index) => (
                <tr
                  role="row"
                  key={run.run_id}
                  className="motion-fade hover:bg-muted/60"
                  style={{
                    animationDelay: `${Math.min(index, 8) * 20}ms`,
                  }}
                >
                  <th
                    role="rowheader"
                    scope="row"
                    className="px-2 py-4 text-left"
                  >
                    <MobileColumnLabel>Старт</MobileColumnLabel>
                    <Link
                      href={`/runs/${encodeURIComponent(run.run_id)}`}
                      className="text-link block font-semibold tabular-nums hover:underline"
                    >
                      {run.started_at ? (
                        <Timestamp value={run.started_at} now={now} />
                      ) : (
                        "Старт не получен"
                      )}
                    </Link>
                  </th>
                  <td role="cell" className="px-2 py-4">
                    <MobileColumnLabel>Результат</MobileColumnLabel>
                    <StatusBadge state={run.status} />
                    {isLateFinish(run) && (
                      <div className="mt-1">
                        <LateMark>С опозданием</LateMark>
                      </div>
                    )}
                  </td>
                  <td role="cell" className="px-2 py-4 tabular-nums">
                    <MobileColumnLabel>Завершение</MobileColumnLabel>
                    <Timestamp value={run.finished_at} now={now} />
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
  const [loaded, setLoaded] = useState(0);
  async function download() {
    setLoaded(0);
    setState("loading");
    try {
      const file = await historyCsv(jobId, undefined, setLoaded);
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
        aria-describedby={
          state === "loading" ? "csv-export-progress" : undefined
        }
        onClick={download}
      >
        {state === "loading" ? (
          <LoaderCircle aria-hidden className="motion-safe:animate-spin" />
        ) : (
          <Download aria-hidden />
        )}
        Скачать всю историю (CSV)
      </Button>
      <p
        id="csv-export-progress"
        role="status"
        className="text-muted-foreground text-sm"
      >
        {state === "loading" &&
          (loaded > 50
            ? `Получено записей: ${loaded}. В истории больше 50 запусков, экспорт может занять время.`
            : "Подготавливаем CSV…")}
      </p>
      {state === "error" && (
        <p role="alert" className="text-destructive text-sm">
          Не удалось скачать историю. Повторите попытку.
        </p>
      )}
    </div>
  );
}
