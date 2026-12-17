"use client";

import { ChevronRight } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import {
  isLateFinish,
  LateMark,
  MobileColumnLabel,
  PageMessage,
  RequestError,
  StatusBadge,
  statusAppearance,
} from "@/components/monitoring";
import { Button } from "@/components/ui/button";
import { ApiError } from "@/lib/api-client";
import { useJob, useJobRuns } from "@/lib/api-hooks";
import {
  formatInterval,
  formatRunDuration,
  formatTime,
} from "@/lib/format-monitoring";
import { deadline, relative, shortTime } from "@/lib/job-view";

export function JobDetails({
  jobId,
  serverTime,
  showHistory,
}: {
  jobId: string;
  serverTime?: string;
  showHistory: boolean;
}) {
  const { data: job, error, isLoading, mutate } = useJob(jobId);
  const [history, setHistory] = useState(showHistory);
  const run = job?.last_run;
  const limit = job && deadline(job);

  return (
    <article className="space-y-8">
      {isLoading && !error && <PageMessage>Загрузка задачи…</PageMessage>}
      {error && (
        <RequestError
          error={error}
          notFound="Задача не найдена."
          retry={() => mutate()}
          stale={Boolean(job)}
        />
      )}
      {job && limit && (
        <>
          <div>
            <h1>{job.name}</h1>
            <p className="identifier">{job.id}</p>
            <div className="condition">
              <StatusBadge state={job.state} />
              <p>
                {limit.label} до{" "}
                <time dateTime={limit.at} title={`${formatTime(limit.at)} UTC`}>
                  {serverTime
                    ? shortTime(limit.at, serverTime)
                    : formatTime(limit.at)}{" "}
                  UTC
                </time>
                {serverTime && ` · ${relative(limit.at, serverTime)}`}
              </p>
              {isLateFinish(job.last_run) && (
                <p>
                  <LateMark>Последний запуск завершён с опозданием</LateMark>
                </p>
              )}
            </div>
          </div>

          <section className="space-y-3">
            <div className="section-title">
              <h2>Последний запуск</h2>
              <button
                type="button"
                aria-expanded={history}
                onClick={() => setHistory(!history)}
              >
                {history ? "Скрыть историю" : "История запусков"}
                <ChevronRight aria-hidden="true" />
              </button>
            </div>
            {run ? (
              <dl className="fields">
                <div>
                  <dt>Результат</dt>
                  <dd>
                    <Link href={`/runs/${encodeURIComponent(run.run_id)}`}>
                      {statusAppearance[run.status].label}
                      {run.exit_code !== null && ` · код ${run.exit_code}`}
                      <ChevronRight aria-hidden="true" />
                    </Link>
                  </dd>
                </div>
                <div>
                  <dt>Начало (UTC)</dt>
                  <dd>{formatTime(run.started_at)}</dd>
                </div>
                <div>
                  <dt>
                    {run.finished_at
                      ? "Завершение (UTC)"
                      : "Срок завершения (UTC)"}
                  </dt>
                  <dd>{formatTime(run.finished_at ?? run.finish_due_at)}</dd>
                </div>
                <div>
                  <dt>Длительность</dt>
                  <dd>{formatRunDuration(run)}</dd>
                </div>
                {run.message && (
                  <div>
                    <dt>Сообщение</dt>
                    <dd>{run.message}</dd>
                  </div>
                )}
              </dl>
            ) : (
              <PageMessage>Запусков пока нет.</PageMessage>
            )}
          </section>

          {history && (
            <RunHistory
              key={jobId}
              jobId={jobId}
              hasJobError={Boolean(error)}
            />
          )}

          <section className="space-y-3">
            <h2>Условия мониторинга</h2>
            <dl className="fields">
              <div>
                <dt>Старт не позже (UTC)</dt>
                <dd>{formatTime(job.next_start_due_at)}</dd>
              </div>
              <div>
                <dt>Интервал запуска</dt>
                <dd>{formatInterval(job.settings.start_interval_seconds)}</dd>
              </div>
              <div>
                <dt>Допустимая длительность</dt>
                <dd>{formatInterval(job.settings.max_duration_seconds)}</dd>
              </div>
              <div>
                <dt>Запас до просрочки старта</dt>
                <dd>{formatInterval(job.settings.start_grace_seconds)}</dd>
              </div>
              <div>
                <dt>Запас до просрочки завершения</dt>
                <dd>
                  {job.settings.finish_grace_seconds == null
                    ? "—"
                    : formatInterval(job.settings.finish_grace_seconds)}
                </dd>
              </div>
            </dl>
          </section>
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
      <h2>История запусков</h2>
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
        <div className="bg-card overflow-x-auto rounded-xl border">
          <table
            role="table"
            className="responsive-table w-full text-left text-sm"
          >
            <thead
              role="rowgroup"
              className="bg-muted text-muted-foreground sr-only border-b md:not-sr-only"
            >
              <tr role="row">
                <th
                  role="columnheader"
                  scope="col"
                  className="px-5 py-3 font-medium"
                >
                  Старт (UTC)
                </th>
                <th
                  role="columnheader"
                  scope="col"
                  className="px-5 py-3 font-medium"
                >
                  Результат
                </th>
                <th
                  role="columnheader"
                  scope="col"
                  className="px-5 py-3 font-medium"
                >
                  Завершение (UTC)
                </th>
                <th
                  role="columnheader"
                  scope="col"
                  className="px-5 py-3 font-medium"
                >
                  Длительность
                </th>
                <th
                  role="columnheader"
                  scope="col"
                  className="px-5 py-3 font-medium"
                >
                  Код выхода
                </th>
                <th
                  role="columnheader"
                  scope="col"
                  className="px-5 py-3 font-medium"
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
                    className="px-5 py-4 text-left whitespace-nowrap"
                  >
                    <MobileColumnLabel>Старт (UTC)</MobileColumnLabel>
                    <Link
                      href={`/runs/${encodeURIComponent(run.run_id)}`}
                      className="text-link font-semibold tabular-nums hover:underline"
                    >
                      {run.started_at
                        ? formatTime(run.started_at)
                        : "Старт не получен"}
                    </Link>
                  </th>
                  <td role="cell" className="px-5 py-4">
                    <MobileColumnLabel>Результат</MobileColumnLabel>
                    <StatusBadge state={run.status} />
                    {isLateFinish(run) && (
                      <div className="mt-1">
                        <LateMark>Завершено с опозданием</LateMark>
                      </div>
                    )}
                  </td>
                  <td
                    role="cell"
                    className="px-5 py-4 whitespace-nowrap tabular-nums"
                  >
                    <MobileColumnLabel>Завершение (UTC)</MobileColumnLabel>
                    {formatTime(run.finished_at)}
                  </td>
                  <td
                    role="cell"
                    className="px-5 py-4 whitespace-nowrap tabular-nums"
                  >
                    <MobileColumnLabel>Длительность</MobileColumnLabel>
                    {formatRunDuration(run)}
                  </td>
                  <td role="cell" className="px-5 py-4 tabular-nums">
                    <MobileColumnLabel>Код выхода</MobileColumnLabel>
                    {run.exit_code ?? "—"}
                  </td>
                  <td
                    role="cell"
                    data-full-width
                    className="text-muted-foreground w-1/4 min-w-40 px-5 py-4 wrap-anywhere"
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
