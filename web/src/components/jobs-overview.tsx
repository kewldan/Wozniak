"use client";

import Link from "next/link";
import { Fragment, useState, useSyncExternalStore } from "react";
import { useJobs } from "@/lib/api-hooks";
import { formatRunDuration } from "@/lib/format-monitoring";
import {
  advice,
  filterJobs,
  hasOldRun,
  hostNames,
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
import { CopyIdentifier } from "./copy-identifier";
import { DeadlineCell } from "./deadline-cell";
import {
  ColumnFilter,
  ColumnHeader,
  JobSearch,
  ResetButton,
} from "./filter-controls";
import { HostsSection } from "./hosts";
import { HostsSummary } from "./hosts-summary";
import { InspectorSkeleton, RowsSkeleton } from "./loading-skeleton";
import { LongText } from "./long-text";
import {
  Advice,
  isLateFinish,
  LateMark,
  PageMessage,
  RequestError,
  StatusBadge,
} from "./monitoring";
import { JobDeadline, Timestamp } from "./timestamp";

// The journal has no columns with duration or the weekly success rate.
const sorts: SortKey[] = ["name", "state", "run", "deadline"];
const narrowQuery = "(width < 1080px)";

function subscribeToWidth(callback: () => void) {
  const query = window.matchMedia(narrowQuery);
  query.addEventListener("change", callback);
  return () => query.removeEventListener("change", callback);
}

function useIsNarrow() {
  return useSyncExternalStore(
    subscribeToWidth,
    () => window.matchMedia(narrowQuery).matches,
    () => false,
  );
}

export function JobsOverview() {
  const { data, error, isLoading, mutate, updatedAt } = useJobs();
  const [params, update] = useUrlState();
  const view = parseJobView(params, sorts);
  const { query, state, host, sort } = view;
  const narrow = useIsNarrow();
  useRememberView("list");

  const all = data?.items ?? [];
  const hosts = hostNames(all);
  if (host && !hosts.includes(host)) hosts.unshift(host);
  const shown = orderJobs(
    filterJobs(all, { query, host, state }),
    sort.key,
    sort.desc,
  );
  const changed =
    !!query ||
    !!state ||
    !!host ||
    sort.key !== "state" ||
    sort.desc !== startsDescending(sort.key);

  // The inspector keeps its job when polling reorders the list or moves the
  // job out of the filter; only the visitor's own changes choose another one.
  const filterKey = JSON.stringify([query, state, host]);
  const [pinned, setPinned] = useState({ id: "", filterKey, open: false });
  const kept = (pinned.filterKey === filterKey ? all : shown).find(
    (job) => job.id === pinned.id,
  );
  const current = kept ?? shown[0];
  if (current && (current.id !== pinned.id || pinned.filterKey !== filterKey)) {
    setPinned({ id: current.id, filterKey, open: !!kept && pinned.open });
  }

  const details = current && <Inspector key={current.id} job={current} />;
  const expanded = narrow && pinned.open;

  return (
    <div className="journal" data-stale={!!error || undefined}>
      <div className="journal-main">
        <div className="table-heading">
          <div>
            <h1>Задачи</h1>
            <HostsSummary />
          </div>
          <JobSearch query={query} update={update} />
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
        {data && data.items.length === 0 && (
          <PageMessage>
            Задачи пока не настроены. Опишите их в config/jobs.yaml и
            перезапустите сервер.
          </PageMessage>
        )}
        {all.length > 0 && (
          <>
            <div className="result-line">
              <p className="hint result-count" role="status">
                Показано {shown.length} из {all.length}
              </p>
              <ResetButton
                onClick={() => update(resetJobView)}
                hidden={!changed}
              />
            </div>
            {shown.length === 0 ? (
              <PageMessage>
                Нет задач с такими условиями. Измените запрос или сбросьте
                фильтры.
              </PageMessage>
            ) : (
              <div className="journal-list">
                <div className="journal-row labels">
                  {sorts.map((key) => {
                    const active = sort.key === key;
                    return (
                      <div key={key}>
                        <ColumnHeader
                          label={sortLabels[key]}
                          active={active}
                          desc={sort.desc}
                          onSort={() =>
                            update(
                              sortPatch({
                                key,
                                desc: active
                                  ? !sort.desc
                                  : startsDescending(key),
                              }),
                            )
                          }
                          filters={
                            key === "state" ? (
                              <>
                                <ColumnFilter
                                  column="Состояние"
                                  value={state ?? "all"}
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
                                  onChange={(next) =>
                                    update({
                                      state: next === "all" ? null : next,
                                    })
                                  }
                                />
                                {(hosts.length > 1 || host) && (
                                  <ColumnFilter
                                    column="Машина"
                                    value={host ?? ""}
                                    options={[
                                      { value: "", label: "Любая" },
                                      ...hosts.map((host) => ({
                                        value: host,
                                        label: host,
                                      })),
                                    ]}
                                    onChange={(next) =>
                                      update({ host: next || null })
                                    }
                                  />
                                )}
                              </>
                            ) : undefined
                          }
                        />
                      </div>
                    );
                  })}
                </div>
                {shown.map((job, index) => {
                  const selected = current?.id === job.id;
                  const open = expanded && selected;
                  return (
                    <Fragment key={job.id}>
                      <JobRow
                        job={job}
                        index={index}
                        // On a narrow screen the row opens its details below.
                        {...(narrow
                          ? { "aria-expanded": open }
                          : { "aria-pressed": selected })}
                        onClick={() =>
                          setPinned({ id: job.id, filterKey, open: !open })
                        }
                      />
                      {open && details}
                    </Fragment>
                  );
                })}
              </div>
            )}
          </>
        )}
      </div>
      <div className="journal-side">
        {!error && !data && isLoading && <InspectorSkeleton />}
        {!narrow && details}
      </div>
      <div className="machine-list" id="machines" tabIndex={-1}>
        <HostsSection hideError={!!error} />
      </div>
    </div>
  );
}

function JobRow({
  job,
  index,
  ...props
}: { job: Job; index: number } & React.ComponentProps<"button">) {
  const run = job.last_run;
  return (
    <button
      type="button"
      className="journal-row motion-row"
      style={{ animationDelay: `${Math.min(index, 8) * 25}ms` }}
      data-state={job.state}
      {...props}
    >
      <strong>{job.name}</strong>
      <span>
        <StatusBadge state={job.state} />
        <span className="text-muted-foreground mt-1 block text-xs wrap-anywhere">
          Машина · {run?.host ?? "—"}
        </span>
      </span>
      <span>
        <small>Последний запуск</small>
        <span>
          {run ? (
            <>
              {!run.started_at && "завершён "}
              <Timestamp value={run.started_at ?? run.finished_at} />
            </>
          ) : (
            "—"
          )}
          {/* A missed start must not hide that the last run failed. */}
          {job.state === "start_overdue" && run && (
            <span className="run-result" data-state={run.status}>
              <StatusBadge state={run.status} />
            </span>
          )}
          {isLateFinish(run) && (
            <span className="block">
              <LateMark>С опозданием</LateMark>
            </span>
          )}
        </span>
      </span>
      <span>
        <small>Контрольный срок</small>
        <DeadlineCell job={job} />
      </span>
    </button>
  );
}

function Inspector({ job }: { job: Job }) {
  const run = job.last_run;
  return (
    <aside
      id="inspector"
      aria-label="Выбранная задача"
      className="motion-enter"
    >
      <h2>{job.name}</h2>
      <p className="identifier">
        <CopyIdentifier value={job.id} label="ID задачи" />
      </p>
      <StatusBadge state={job.state} />
      <p className="hint">Машина последнего запуска · {run?.host ?? "—"}</p>
      <p className="hint">
        <JobDeadline job={job} />
      </p>
      <Advice>
        {advice(job.state, {
          jobId: job.id,
          host: run?.host,
          code: run?.exit_code,
        })}
      </Advice>
      <hr />
      <h3>Последний запуск</h3>
      {run ? (
        <>
          <p className="hint">
            {run.started_at ? (
              <>
                Старт <Timestamp value={run.started_at} />
              </>
            ) : (
              "Старт не получен"
            )}
          </p>
          {hasOldRun(job) ? (
            <p>
              Запуск из прошлого периода наблюдения. На текущее состояние задачи
              он не влияет.
            </p>
          ) : (
            <StatusBadge state={run.status} />
          )}
          {isLateFinish(run) && <LateMark>С опозданием</LateMark>}
          {run.message && <LongText>{run.message}</LongText>}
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
                  future={!run.finished_at}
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
      <Link
        className="touch-target text-link font-semibold"
        href={`/jobs/${encodeURIComponent(job.id)}`}
      >
        История запусков
      </Link>
    </aside>
  );
}
