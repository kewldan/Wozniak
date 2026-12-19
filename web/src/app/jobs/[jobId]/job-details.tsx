"use client";

import Link from "next/link";
import { useState } from "react";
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
  formatInterval,
  formatRunDuration,
  formatTime,
} from "@/lib/format-monitoring";
import { historyCsv } from "@/lib/history-csv";

export function JobDetails({ jobId }: { jobId: string }) {
  const { data: job, error, isLoading, mutate } = useJob(jobId);

  return (
    <div className="space-y-5">
      <Link href="/" className="text-link text-sm hover:underline">
        ← Все задачи
      </Link>

      {isLoading && !error && <PageMessage>Загрузка задачи…</PageMessage>}
      {error && (
        <RequestError
          error={error}
          notFound="Задача не найдена."
          retry={() => mutate()}
          stale={Boolean(job)}
        />
      )}
      {job && (
        <>
          <div>
            <div className="flex flex-wrap items-center gap-3">
              <h1 className="text-3xl font-semibold tracking-tight">
                {job.name}
              </h1>
              <StatusBadge state={job.state} />
            </div>
            <p className="text-muted-foreground mt-1 text-sm wrap-anywhere">
              {job.id}
            </p>
            {isLateFinish(job.last_run) && (
              <p className="mt-1">
                <LateMark>Последний запуск завершён с опозданием</LateMark>
              </p>
            )}
          </div>

          <section className="space-y-3">
            <h2 className="text-lg font-semibold">Параметры задания</h2>
            <dl className="bg-card grid gap-4 rounded-xl border p-5 sm:grid-cols-2 lg:grid-cols-4">
              {(
                [
                  ["Интервал запуска", job.settings.start_interval_seconds],
                  [
                    "Допустимая длительность",
                    job.settings.max_duration_seconds,
                  ],
                  [
                    "Запас до просрочки старта",
                    job.settings.start_grace_seconds,
                  ],
                  [
                    "Запас до просрочки завершения",
                    job.settings.finish_grace_seconds,
                  ],
                ] as const
              ).map(([label, seconds]) => (
                <div key={label}>
                  <dt className="text-muted-foreground text-sm">{label}</dt>
                  <dd className="mt-1 font-medium tabular-nums">
                    {formatInterval(seconds)}
                  </dd>
                </div>
              ))}
            </dl>
          </section>

          <RunHistory key={jobId} jobId={jobId} hasJobError={Boolean(error)} />
        </>
      )}
    </div>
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
        <h2 className="text-lg font-semibold">История запусков</h2>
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
