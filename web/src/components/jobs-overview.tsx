"use client";

import Link from "next/link";
import {
  Fragment,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { useJobs } from "@/lib/api-hooks";
import { formatRunDuration } from "@/lib/format-monitoring";
import {
  advice,
  filterJobs,
  hasOldRun,
  issue,
  type Job,
  orderJobs,
  type StateFilter,
  sortKeys,
} from "@/lib/job-view";
import { parseJobView } from "@/lib/url-state";
import { useRememberView, useUrlState } from "@/lib/use-url-state";
import { CopyIdentifier } from "./copy-identifier";
import { DeadlineCell } from "./deadline-cell";
import { JobFilterBar, JobSearch } from "./filter-controls";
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

// The journal has no column with the weekly success rate.
const sorts = sortKeys.filter((key) => key !== "success");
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
  const matching = filterJobs(all, { query, host, state: null });
  const shown = orderJobs(
    filterJobs(all, { query, host, state }),
    sort.key,
    sort.desc,
  );
  const tabs: { name: string; state: StateFilter; count: number }[] = [
    { name: "Все", state: null, count: matching.length },
    {
      name: "Требуют внимания",
      state: "problems",
      count: matching.filter(issue).length,
    },
    {
      name: "Выполняются",
      state: "running",
      count: matching.filter((job) => job.state === "running").length,
    },
  ];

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
            <StateTabs
              tabs={tabs}
              state={state}
              onChange={(next) => update({ state: next })}
            />
            <JobFilterBar
              jobs={all}
              view={view}
              sorts={sorts}
              update={update}
            />
            <p className="hint result-count" role="status">
              Показано {shown.length} из {all.length}
            </p>
            {shown.length === 0 ? (
              <PageMessage>
                Нет задач с такими условиями. Измените запрос или сбросьте
                фильтры.
              </PageMessage>
            ) : (
              <div className="journal-list">
                <div className="journal-row labels">
                  <span>Задача</span>
                  <span>Состояние</span>
                  <span>Последний запуск</span>
                  <span>Контрольный срок</span>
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

function StateTabs({
  tabs,
  state,
  onChange,
}: {
  tabs: { name: string; state: StateFilter; count: number }[];
  state: StateFilter;
  onChange: (state: StateFilter) => void;
}) {
  const container = useRef<HTMLDivElement>(null);
  const [indicator, setIndicator] = useState({ left: 0, width: 0 });

  // biome-ignore lint/correctness/useExhaustiveDependencies: `state` moves the pressed tab.
  useLayoutEffect(() => {
    const element = container.current;
    if (!element) return;

    function measure() {
      const active = element?.querySelector<HTMLElement>(
        '[aria-pressed="true"]',
      );
      setIndicator({
        left: active?.offsetLeft ?? 0,
        width: active?.offsetWidth ?? 0,
      });
    }

    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    for (const button of element.querySelectorAll("button"))
      observer.observe(button);
    return () => observer.disconnect();
  }, [state]);

  return (
    <div className="filters" ref={container}>
      {tabs.map((tab) => (
        <button
          type="button"
          key={tab.name}
          aria-pressed={state === tab.state}
          onClick={() => onChange(tab.state)}
        >
          {tab.name} <span>{tab.count}</span>
        </button>
      ))}
      <span
        className="filters-indicator"
        aria-hidden="true"
        style={{
          width: indicator.width,
          transform: `translateX(${indicator.left}px)`,
        }}
      />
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
