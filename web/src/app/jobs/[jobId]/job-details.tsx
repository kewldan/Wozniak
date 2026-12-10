"use client";

import Link from "next/link";
import { useState } from "react";
import {
  isLateFinish,
  LateMark,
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

export function JobDetails({ jobId }: { jobId: string }) {
  const { data: job, error, isLoading, mutate } = useJob(jobId);

  return (
    <div className="space-y-5">
      <Link href="/" className="text-link text-sm hover:underline">
        ← Все задачи
      </Link>

      {isLoading && <PageMessage>Загрузка задачи…</PageMessage>}
      {error && (
        <RequestError
          error={error}
          notFound="Задача не найдена."
          retry={() => void mutate()}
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
            <p className="text-muted-foreground mt-1 text-sm">{job.id}</p>
            {isLateFinish(job.last_run) && (
              <p className="mt-1">
                <LateMark>Последний запуск завершён с опозданием</LateMark>
              </p>
            )}
          </div>

          <section className="space-y-3">
            <h2 className="text-lg font-semibold">Параметры задания</h2>
            <dl className="bg-card grid gap-4 rounded-xl border p-5 sm:grid-cols-3">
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

          <RunHistory key={jobId} jobId={jobId} />
        </>
      )}
    </div>
  );
}

function RunHistory({ jobId }: { jobId: string }) {
  const [cursors, setCursors] = useState<string[]>([]);
  const cursor = cursors.at(-1) ?? null;
  const { data, error, isLoading, mutate } = useJobRuns(jobId, cursor);
  const nextCursor = data?.next_cursor;
  const staleCursor =
    error instanceof ApiError && error.code === "invalid_cursor";

  return (
    <section className="space-y-3">
      <h2 className="text-lg font-semibold">История запусков</h2>
      {isLoading && <PageMessage>Загрузка истории…</PageMessage>}
      {error && (
        <RequestError
          error={error}
          retry={() => (staleCursor ? setCursors([]) : void mutate())}
        />
      )}
      {data && data.items.length === 0 && (
        <PageMessage>У этой задачи пока нет запусков.</PageMessage>
      )}
      {data && data.items.length > 0 && (
        <div className="bg-card overflow-x-auto rounded-xl border">
          <table className="w-full text-left text-sm">
            <thead className="bg-muted text-muted-foreground border-b">
              <tr>
                <th scope="col" className="px-5 py-3 font-medium">
                  Старт (UTC)
                </th>
                <th scope="col" className="px-5 py-3 font-medium">
                  Результат
                </th>
                <th scope="col" className="px-5 py-3 font-medium">
                  Завершение (UTC)
                </th>
                <th scope="col" className="px-5 py-3 font-medium">
                  Длительность
                </th>
                <th scope="col" className="px-5 py-3 font-medium">
                  Код выхода
                </th>
                <th scope="col" className="px-5 py-3 font-medium">
                  Пояснение
                </th>
              </tr>
            </thead>
            <tbody className="divide-border divide-y">
              {data.items.map((run) => (
                <tr key={run.run_id} className="hover:bg-muted/60">
                  <th
                    scope="row"
                    className="px-5 py-4 text-left whitespace-nowrap"
                  >
                    <Link
                      href={`/runs/${encodeURIComponent(run.run_id)}`}
                      className="text-link font-semibold tabular-nums hover:underline"
                    >
                      {run.started_at
                        ? formatTime(run.started_at)
                        : "Старт не получен"}
                    </Link>
                  </th>
                  <td className="px-5 py-4">
                    <StatusBadge state={run.status} />
                    {isLateFinish(run) && (
                      <div className="mt-1">
                        <LateMark>Завершено с опозданием</LateMark>
                      </div>
                    )}
                  </td>
                  <td className="px-5 py-4 whitespace-nowrap tabular-nums">
                    {formatTime(run.finished_at)}
                  </td>
                  <td className="px-5 py-4 whitespace-nowrap tabular-nums">
                    {formatRunDuration(run)}
                  </td>
                  <td className="px-5 py-4 tabular-nums">
                    {run.exit_code ?? "—"}
                  </td>
                  <td className="text-muted-foreground w-1/4 min-w-40 px-5 py-4 wrap-anywhere">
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
