"use client";

import { ChevronRight } from "lucide-react";
import Link from "next/link";
import { Fragment, useState } from "react";
import { useJobs } from "@/lib/api-hooks";
import {
  formatInterval,
  formatPercent,
  formatRunDuration,
} from "@/lib/format-monitoring";
import {
  advice,
  filterJobs,
  hasOldRun,
  hostNames,
  issue,
  type Job,
  jobStates,
  orderJobs,
  type SortKey,
  sortLabels,
  startsDescending,
  stateLabel,
} from "@/lib/job-view";
import { parseJobView, resetJobView, sortPatch } from "@/lib/url-state";
import { useRememberView, useUrlState } from "@/lib/use-url-state";
import { DeadlineCell } from "./deadline-cell";
import {
  ColumnFilter,
  ColumnHeader,
  JobSearch,
  ResetButton,
} from "./filter-controls";
import { HostsSummary } from "./hosts-summary";
import { RowsSkeleton } from "./loading-skeleton";
import { LongText } from "./long-text";
import {
  Advice,
  isLateFinish,
  LateMark,
  MobileColumnLabel,
  RequestError,
  StatusBadge,
} from "./monitoring";
import { Timestamp } from "./timestamp";

const columns: SortKey[] = [
  "name",
  "state",
  "run",
  "duration",
  "deadline",
  "success",
];

export function JobsTable() {
  const { data, error, isLoading, mutate, updatedAt } = useJobs();
  const [params, update] = useUrlState();
  const view = parseJobView(params, columns);
  useRememberView("list");
  const all = data?.items ?? [];
  const hosts = hostNames(all);
  if (view.host && !hosts.includes(view.host)) hosts.unshift(view.host);
  const shown = orderJobs(filterJobs(all, view), view.sort.key, view.sort.desc);
  const overdue = all.filter((job) => issue(job) && job.state !== "failed");
  const failed = all.filter(
    (job) => job.last_run?.status === "failed" && !hasOldRun(job),
  );
  const changed =
    !!view.query ||
    !!view.state ||
    !!view.host ||
    view.sort.key !== "state" ||
    view.sort.desc !== startsDescending(view.sort.key);

  return (
    <div className="registry" data-stale={!!error || undefined}>
      <div className="table-heading">
        <div>
          <h1>Все задачи</h1>
          <HostsSummary />
        </div>
        <JobSearch query={view.query} update={update} />
      </div>
      {error !== undefined && (
        <RequestError
          error={error}
          retry={() => mutate()}
          updatedAt={updatedAt}
          stale={!!data}
        />
      )}
      {!error && !data && isLoading && (
        <RowsSkeleton label="Загрузка списка задач" />
      )}
      {data && (
        <>
          <div className="result-line">
            <p className="hint result-count" role="status">
              Показано {shown.length} из {all.length} · Просрочено:{" "}
              {overdue.length} · Последний запуск с ошибкой: {failed.length}
            </p>
            <ResetButton
              onClick={() => update(resetJobView)}
              hidden={!changed}
            />
          </div>
          <div className="sheet">
            <table role="table" aria-label="Состояние задач">
              <thead role="rowgroup">
                <tr role="row">
                  {columns.map((key) => {
                    const active = view.sort.key === key;
                    return (
                      <th
                        key={key}
                        role="columnheader"
                        scope="col"
                        aria-sort={
                          active
                            ? view.sort.desc
                              ? "descending"
                              : "ascending"
                            : undefined
                        }
                      >
                        <ColumnHeader
                          label={sortLabels[key]}
                          active={active}
                          desc={view.sort.desc}
                          onSort={() =>
                            update(
                              sortPatch({
                                key,
                                desc: active
                                  ? !view.sort.desc
                                  : startsDescending(key),
                              }),
                            )
                          }
                          filters={
                            key === "state" ? (
                              <>
                                <ColumnFilter
                                  column="Состояние"
                                  value={view.state ?? "all"}
                                  options={[
                                    { value: "all", label: "Любое" },
                                    {
                                      value: "problems",
                                      label: "Требуют внимания",
                                    },
                                    ...jobStates.map((state) => ({
                                      value: state,
                                      label: stateLabel(state),
                                    })),
                                  ]}
                                  onChange={(state) =>
                                    update({
                                      state: state === "all" ? null : state,
                                    })
                                  }
                                />
                                {(hosts.length > 1 || view.host) && (
                                  <ColumnFilter
                                    column="Машина"
                                    value={view.host ?? ""}
                                    options={[
                                      { value: "", label: "Любая" },
                                      ...hosts.map((host) => ({
                                        value: host,
                                        label: host,
                                      })),
                                    ]}
                                    onChange={(host) =>
                                      update({ host: host || null })
                                    }
                                  />
                                )}
                              </>
                            ) : undefined
                          }
                        />
                      </th>
                    );
                  })}
                </tr>
              </thead>
              <JobRows jobs={shown} />
            </table>
            {!shown.length && (
              <p className="hint p-4" role="status">
                {all.length
                  ? "Нет задач с такими условиями. Измените запрос или сбросьте фильтры."
                  : "Задачи пока не настроены. Опишите их в config/jobs.yaml и перезапустите сервер."}
              </p>
            )}
          </div>
        </>
      )}
    </div>
  );
}

function JobRows({ jobs }: { jobs: Job[] }) {
  const [expanded, setExpanded] = useState<string | null>(null);
  return (
    <tbody role="rowgroup">
      {jobs.map((job) => {
        const run = job.last_run;
        const open = expanded === job.id;
        const url = `/jobs/${encodeURIComponent(job.id)}`;
        return (
          <Fragment key={job.id}>
            <tr
              role="row"
              className={open ? "selected" : undefined}
              data-state={job.state}
            >
              <th role="rowheader" scope="row">
                <div className="task-name">
                  <button
                    type="button"
                    aria-expanded={open}
                    aria-label={`Подробности задачи ${job.name}`}
                    onClick={() => setExpanded(open ? null : job.id)}
                  >
                    <ChevronRight aria-hidden="true" />
                  </button>
                  <Link href={url}>
                    {job.name}
                    <small>{job.id}</small>
                  </Link>
                </div>
              </th>
              <td role="cell">
                <StatusBadge state={job.state} />
                <small className="wrap-anywhere">
                  Машина · {run?.host ?? "—"}
                </small>
              </td>
              <td role="cell">
                <MobileColumnLabel>{sortLabels.run}</MobileColumnLabel>
                {run ? (
                  <Link
                    href={`/runs/${encodeURIComponent(run.run_id)}`}
                    title="Открыть запуск"
                  >
                    {!run.started_at && "завершён "}
                    <Timestamp value={run.started_at ?? run.finished_at} />
                    {hasOldRun(job) ? (
                      <small>из прошлого периода</small>
                    ) : (
                      run.status !== job.state && (
                        <small data-state={run.status}>
                          {stateLabel(run.status)}
                        </small>
                      )
                    )}
                    {isLateFinish(run) && <LateMark>С опозданием</LateMark>}
                  </Link>
                ) : (
                  "—"
                )}
              </td>
              <td role="cell">
                <MobileColumnLabel>{sortLabels.duration}</MobileColumnLabel>
                {run ? formatRunDuration(run) : "—"}
              </td>
              <td role="cell">
                <MobileColumnLabel>{sortLabels.deadline}</MobileColumnLabel>
                <DeadlineCell job={job} />
              </td>
              <td role="cell">
                <MobileColumnLabel>{sortLabels.success}</MobileColumnLabel>
                {formatPercent(job.weekly_success_percent)}
              </td>
            </tr>
            {open && (
              <tr role="row" className="extra motion-fade">
                <td role="cell" colSpan={columns.length}>
                  <Advice>
                    {advice(job.state, {
                      jobId: job.id,
                      host: run?.host,
                      code: run?.exit_code,
                    })}
                  </Advice>
                  {run?.message && <LongText>{run.message}</LongText>}
                  <p>
                    Интервал запуска{" "}
                    {formatInterval(job.settings.start_interval_seconds)} ·
                    Запас на старт{" "}
                    {formatInterval(job.settings.start_grace_seconds)} ·
                    Допустимая длительность{" "}
                    {formatInterval(job.settings.max_duration_seconds)}
                  </p>
                  <div className="actions">
                    <Link href={url}>Открыть задачу</Link>
                    {run && (
                      <Link href={`/runs/${encodeURIComponent(run.run_id)}`}>
                        Открыть запуск
                      </Link>
                    )}
                  </div>
                </td>
              </tr>
            )}
          </Fragment>
        );
      })}
    </tbody>
  );
}
