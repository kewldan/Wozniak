"use client";

import { Search } from "lucide-react";
import Link from "next/link";

import { useState } from "react";
import { useJobs } from "@/lib/api-hooks";
import { formatRunDuration } from "@/lib/format-monitoring";
import { issue, type Job, orderJobs, reason } from "@/lib/job-view";
import { CopyIdentifier } from "./copy-identifier";
import { HostsSection } from "./hosts";
import { JobTable } from "./job-table";
import { RowsSkeleton, Skeleton } from "./loading-skeleton";
import {
  isLateFinish,
  LateMark,
  PageMessage,
  RequestError,
  StatusBadge,
  statusAppearance,
} from "./monitoring";

import { Timestamp } from "./timestamp";

const jobPath = (id: string) => `/jobs/${encodeURIComponent(id)}`;

function filterJobs(jobs: Job[], query: string) {
  const search = query.trim().toLowerCase();
  return jobs.filter((job) =>
    [job.name, job.id, statusAppearance[job.state].label, reason(job)]
      .join(" ")
      .toLowerCase()
      .includes(search),
  );
}

function JobSearch({
  query,
  onChange,
}: {
  query: string;
  onChange: (query: string) => void;
}) {
  return (
    <label className="job-search">
      <Search aria-hidden="true" />
      <input
        type="search"
        aria-label="Поиск задач"
        placeholder="Поиск задач"
        value={query}
        onChange={(event) => onChange(event.target.value)}
      />
    </label>
  );
}

export function JobsOverview() {
  const { data, error, isLoading, mutate } = useJobs();
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState(0);
  const [selected, setSelected] = useState<string>();
  const jobs = filterJobs(orderJobs(data?.items ?? []), query);
  const groups = [
    { name: "Все", items: jobs },
    { name: "Требуют внимания", items: jobs.filter(issue) },
    { name: "В работе", items: jobs.filter((j) => j.state === "running") },
  ];
  const shown = groups[filter].items;
  const current = shown.find((j) => j.id === selected) ?? shown[0];
  return (
    <div className="journal">
      <div className="journal-main">
        <div className="table-heading">
          <h1>Задачи</h1>
          <JobSearch query={query} onChange={setQuery} />
        </div>
        {error && (
          <RequestError error={error} retry={() => mutate()} stale={!!data} />
        )}
        {!error && !data && isLoading && (
          <RowsSkeleton label="Загрузка списка задач" />
        )}
        {data && (
          <>
            <div className="filters">
              {groups.map(({ name, items }, index) => (
                <button
                  type="button"
                  key={name}
                  aria-pressed={filter === index}
                  onClick={() => setFilter(index)}
                >
                  {name} <span>{items.length}</span>
                </button>
              ))}
            </div>
            {shown.length === 0 ? (
              <PageMessage>
                {data.items.length
                  ? "Нет подходящих задач."
                  : "Задачи пока не настроены."}
              </PageMessage>
            ) : (
              <div className="journal-list">
                <div className="journal-row labels">
                  <span>Задача</span>
                  <span>Состояние</span>
                  <span>Последний запуск</span>
                  <span>Старт не позже</span>
                </div>
                {shown.map((job) => {
                  const run = job.last_run;
                  const lastRunAt = run?.started_at ?? run?.finished_at;
                  return (
                    <button
                      type="button"
                      className="journal-row"
                      key={job.id}
                      data-state={job.state}
                      aria-pressed={current === job}
                      onClick={() => {
                        setSelected(job.id);
                        if (window.matchMedia("(width < 1080px)").matches)
                          document.getElementById("inspector")?.focus();
                      }}
                    >
                      <strong>{job.name}</strong>
                      <span>
                        <StatusBadge state={job.state} />
                        <span className="text-muted-foreground mt-1 block text-xs wrap-anywhere">
                          Машина · {run?.host ?? "—"}
                        </span>
                        {isLateFinish(job.last_run) && (
                          <LateMark>С опозданием</LateMark>
                        )}
                      </span>
                      <span>
                        <small>Последний запуск</small>
                        {lastRunAt ? (
                          <>
                            {!run?.started_at && "Завершение · "}
                            <Timestamp
                              value={lastRunAt}
                              now={data.server_time}
                            />
                          </>
                        ) : (
                          "—"
                        )}
                      </span>
                      <span>
                        <small>Старт не позже</small>
                        <Timestamp
                          value={job.next_start_due_at}
                          now={data.server_time}
                        />
                      </span>
                    </button>
                  );
                })}
              </div>
            )}
          </>
        )}
      </div>
      {!error && !data && isLoading && (
        <aside
          role="status"
          aria-label="Загрузка выбранной задачи"
          className="space-y-3"
        >
          <Skeleton className="h-7 w-4/5" />
          <Skeleton className="h-4 w-32" />
          <Skeleton className="h-16 w-full" />
        </aside>
      )}
      {current && (
        <Inspector key={current.id} job={current} now={data?.server_time} />
      )}
      <div className="machine-list">
        <HostsSection hideError={!!error} />
      </div>
    </div>
  );
}
function Inspector({ job, now }: { job: Job; now?: string }) {
  const run = job.last_run;
  return (
    <aside id="inspector" tabIndex={-1} aria-label="Выбранная задача">
      <h2>{job.name}</h2>
      <p className="identifier">
        <CopyIdentifier value={job.id} label="ID задачи" />
      </p>
      <StatusBadge state={job.state} />
      <p className="hint">Машина последнего запуска · {run?.host ?? "—"}</p>
      <p className="hint">
        Старт не позже · <Timestamp value={job.next_start_due_at} now={now} />
      </p>
      <hr />
      <h3>Последний запуск</h3>
      {run ? (
        <>
          <p className="hint">
            {run.started_at ? (
              <Timestamp value={run.started_at} now={now} />
            ) : (
              "Старт не получен"
            )}
          </p>
          <StatusBadge state={run.status} />
          {isLateFinish(run) && <LateMark>С опозданием</LateMark>}
          {run.message && <p>{run.message}</p>}
          <dl className="fields">
            <div>
              <dt>Код выхода</dt>
              <dd>{run.exit_code ?? "—"}</dd>
            </div>
            <div>
              <dt>Длительность</dt>
              <dd>{formatRunDuration(run)}</dd>
            </div>
            <div>
              <dt>{run.finished_at ? "Завершение" : "Срок завершения"}</dt>
              <dd>
                <Timestamp
                  value={run.finished_at ?? run.finish_due_at}
                  now={now}
                />
              </dd>
            </div>
          </dl>
          <Link
            className="open-run"
            href={`/runs/${encodeURIComponent(run.run_id)}`}
          >
            Открыть запуск
          </Link>
        </>
      ) : (
        <p>Запусков пока нет.</p>
      )}
      <Link className="text-link font-semibold" href={jobPath(job.id)}>
        История запусков
      </Link>
    </aside>
  );
}
export function JobsTable() {
  const { data, error, isLoading, mutate } = useJobs();
  const [query, setQuery] = useState("");

  return (
    <div className="registry">
      {!data && <h1>Все задачи</h1>}
      <div className="space-y-3">
        {error && (
          <RequestError
            error={error}
            retry={() => mutate()}
            stale={Boolean(data)}
          />
        )}
        {!error && !data && isLoading && (
          <RowsSkeleton label="Загрузка списка задач" />
        )}
      </div>
      {data && (
        <JobTable
          jobs={data.items}
          shown={filterJobs(data.items, query)}
          now={data.server_time}
          search={<JobSearch query={query} onChange={setQuery} />}
        />
      )}
    </div>
  );
}
