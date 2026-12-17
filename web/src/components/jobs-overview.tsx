"use client";

import { Search } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { JobDetails } from "@/app/jobs/[jobId]/job-details";
import { useJobs } from "@/lib/api-hooks";
import { issue, type Job, orderJobs, reason, shortTime } from "@/lib/job-view";
import { HostsSection } from "./hosts";
import { JobTable } from "./job-table";
import { PageMessage, RequestError, statusAppearance } from "./monitoring";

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

export function JobsOverview({ jobId }: { jobId?: string }) {
  const { data, error, isLoading, mutate } = useJobs();
  const router = useRouter();
  const [query, setQuery] = useState("");
  const [initialId, setInitialId] = useState<string>();
  const jobs = orderJobs(data?.items ?? []);
  const selectedId =
    jobId ??
    (jobs.some((job) => job.id === initialId) ? initialId : jobs[0]?.id);
  if (!jobId && selectedId && initialId !== selectedId) {
    setInitialId(selectedId);
  }

  const shown = filterJobs(jobs, query);
  const groups = [
    { label: "Сбои и просрочки", jobs: shown.filter(issue) },
    { label: "Остальные задачи", jobs: shown.filter((job) => !issue(job)) },
  ];

  return (
    <div className="workspace">
      <aside aria-label="Задачи">
        {jobs.length > 0 && (
          <>
            <select
              className="job-picker"
              aria-label="Выбрать задачу"
              value={
                jobs.some((job) => job.id === selectedId) ? selectedId : ""
              }
              onChange={(event) => router.push(jobPath(event.target.value))}
            >
              <option disabled value="">
                Выберите задачу
              </option>
              {jobs.map((job) => (
                <option key={job.id} value={job.id}>
                  {job.name} · {statusAppearance[job.state].label}
                </option>
              ))}
            </select>
            <div className="directory">
              <JobSearch query={query} onChange={setQuery} />
              {shown.length === 0 && <p className="hint">Нет совпадений</p>}
              {groups.map(({ label, jobs }) =>
                jobs.length > 0 ? (
                  <section key={label}>
                    <h2>
                      {label} <span>{jobs.length}</span>
                    </h2>
                    <ul>
                      {jobs.map((job) => {
                        const { icon: Icon, label } =
                          statusAppearance[job.state];
                        return (
                          <li key={job.id}>
                            <Link
                              href={jobPath(job.id)}
                              aria-current={
                                selectedId === job.id ? "page" : undefined
                              }
                            >
                              <Icon aria-hidden="true" />
                              <span>
                                {job.name}
                                <small>
                                  {label}
                                  {data &&
                                    ` · ${shortTime(job.state_since, data.server_time)}`}
                                </small>
                              </span>
                            </Link>
                          </li>
                        );
                      })}
                    </ul>
                  </section>
                ) : null,
              )}
            </div>
          </>
        )}
        {error && selectedId && (
          <p className="hint" role="status">
            Список задач не обновился.
          </p>
        )}
      </aside>
      <div className="overview space-y-8">
        {selectedId ? (
          <JobDetails
            key={selectedId}
            jobId={selectedId}
            serverTime={data?.server_time}
            showHistory={Boolean(jobId)}
          />
        ) : (
          <>
            <h1>Задачи</h1>
            {error && <RequestError error={error} retry={() => mutate()} />}
            {!error && isLoading && (
              <PageMessage>Загрузка списка задач…</PageMessage>
            )}
            {!error && data && (
              <PageMessage>Задачи пока не настроены.</PageMessage>
            )}
          </>
        )}
        {!jobId && <HostsSection hideError={Boolean(error)} />}
      </div>
    </div>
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
        {!error && isLoading && (
          <PageMessage>Загрузка списка задач…</PageMessage>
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
