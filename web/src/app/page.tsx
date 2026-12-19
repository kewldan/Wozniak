"use client";

import Link from "next/link";
import { HostsSection } from "@/components/hosts";
import {
  isLateFinish,
  LateMark,
  MobileColumnLabel,
  PageMessage,
  RequestError,
  RunStatusText,
  StatusBadge,
} from "@/components/monitoring";
import { useJobs } from "@/lib/api-hooks";
import {
  formatCompactTime,
  formatDuration,
  formatTime,
} from "@/lib/format-monitoring";

export default function Home() {
  const { data, error, isLoading, mutate } = useJobs();

  return (
    <div className="space-y-10">
      <div className="space-y-6">
        <h1 className="text-3xl font-semibold tracking-tight sm:text-4xl">
          Задачи
        </h1>

        {isLoading && !error && (
          <PageMessage>Загрузка списка задач…</PageMessage>
        )}
        {error && (
          <RequestError
            error={error}
            retry={() => mutate()}
            stale={Boolean(data?.items.length)}
          />
        )}
        {!error && data && data.items.length === 0 && (
          <PageMessage>Задачи пока не настроены.</PageMessage>
        )}
        {data && data.items.length > 0 && (
          <div className="bg-card overflow-x-auto rounded-xl border">
            <table
              role="table"
              className="responsive-table w-full min-w-184 text-left text-sm"
            >
              <thead
                role="rowgroup"
                className="bg-muted sr-only border-b md:not-sr-only"
              >
                <tr role="row">
                  <th
                    role="columnheader"
                    scope="col"
                    className="w-[27%] px-5 py-3.5 font-semibold"
                  >
                    Задача
                  </th>
                  <th
                    role="columnheader"
                    scope="col"
                    className="w-1/4 px-5 py-3.5 font-semibold"
                  >
                    Статус
                  </th>
                  <th
                    role="columnheader"
                    scope="col"
                    className="w-1/4 px-5 py-3.5 font-semibold"
                  >
                    Последний запуск (UTC)
                  </th>
                  <th
                    role="columnheader"
                    scope="col"
                    className="px-5 py-3.5 font-semibold"
                  >
                    Старт не позже (UTC)
                  </th>
                </tr>
              </thead>
              <tbody role="rowgroup" className="divide-border divide-y">
                {data.items.map((job) => {
                  const run = job.last_run;

                  return (
                    <tr role="row" key={job.id} className="hover:bg-muted/60">
                      <th
                        role="rowheader"
                        scope="row"
                        className="px-5 py-3.5 font-normal"
                      >
                        <Link
                          href={`/jobs/${encodeURIComponent(job.id)}`}
                          className="text-link decoration-link/35 hover:decoration-link font-semibold underline underline-offset-4"
                        >
                          {job.name}
                        </Link>
                        <div className="text-muted-foreground mt-1 font-mono text-xs">
                          {job.id}
                        </div>
                        <div className="text-muted-foreground mt-1 text-xs tabular-nums">
                          Успешно за 7 дней ·{" "}
                          {job.weekly_success_percent === undefined
                            ? "—"
                            : `${job.weekly_success_percent.toLocaleString(
                                "ru-RU",
                                { maximumFractionDigits: 1 },
                              )} %`}
                        </div>
                      </th>
                      <td role="cell" data-full-width className="px-5 py-3.5">
                        <MobileColumnLabel>Статус</MobileColumnLabel>
                        <StatusBadge state={job.state} />
                      </td>
                      <td role="cell" className="px-5 py-3.5">
                        <MobileColumnLabel>
                          Последний запуск (UTC)
                        </MobileColumnLabel>
                        {run ? (
                          <div className="space-y-0.5">
                            <div className="whitespace-nowrap">
                              {run.started_at === null && "Завершение: "}
                              <CompactTimestamp
                                value={run.started_at ?? run.finished_at}
                                serverTime={data.server_time}
                              />
                            </div>
                            <div className="text-muted-foreground text-xs tabular-nums">
                              <RunStatusText state={run.status} />
                              {run.duration_ms !== null &&
                                ` · ${formatDuration(run.duration_ms)}`}
                            </div>
                            {isLateFinish(run) && (
                              <LateMark>Завершено с опозданием</LateMark>
                            )}
                          </div>
                        ) : (
                          <span className="text-muted-foreground">
                            Запусков пока нет
                          </span>
                        )}
                      </td>
                      <td role="cell" className="px-5 py-3.5 whitespace-nowrap">
                        <MobileColumnLabel>
                          Старт не позже (UTC)
                        </MobileColumnLabel>
                        <CompactTimestamp
                          value={job.next_start_due_at}
                          serverTime={data.server_time}
                        />
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
      <HostsSection />
    </div>
  );
}

function CompactTimestamp({
  value,
  serverTime,
}: {
  value: string | null;
  serverTime: string;
}) {
  if (value === null) {
    return "—";
  }

  return (
    <time
      dateTime={value}
      title={`${formatTime(value)} UTC`}
      className="tabular-nums"
    >
      {formatCompactTime(value, serverTime)}
    </time>
  );
}
