import { ArrowDown, ArrowUp, ChevronRight } from "lucide-react";
import Link from "next/link";
import { Fragment, type ReactNode, useState } from "react";
import {
  formatInterval,
  formatRunDuration,
  formatTime,
} from "@/lib/format-monitoring";
import {
  columns,
  deadline,
  issue,
  type Job,
  orderJobs,
  reason,
  relative,
  shortTime,
} from "@/lib/job-view";
import {
  isLateFinish,
  LateMark,
  MobileColumnLabel,
  StatusBadge,
  statusAppearance,
} from "./monitoring";

export function JobTable({
  jobs,
  shown,
  now,
  search,
}: {
  jobs: Job[];
  shown: Job[];
  now: string;
  search: ReactNode;
}) {
  const [sort, setSort] = useState({ column: 1, desc: false });
  const [expanded, setExpanded] = useState<string | null>(null);
  const failures = jobs.filter((j) => j.state === "failed").length;
  const overdue = jobs.filter(issue).length - failures;
  const Arrow = sort.desc ? ArrowDown : ArrowUp;
  return (
    <section className="job-table">
      <div className="table-heading">
        <div>
          <h1>Все задачи</h1>
          <p aria-live="polite">
            Показано {shown.length} из {jobs.length} ·{" "}
            <span data-state={overdue > 0 ? "start_overdue" : undefined}>
              Просрочек {overdue}
            </span>{" "}
            ·{" "}
            <span data-state={failures > 0 ? "failed" : undefined}>
              Ошибок {failures}
            </span>
          </p>
        </div>
        {search}
      </div>
      <div className="mobile-sort">
        <label>
          Сортировка
          <select
            value={sort.column}
            onChange={(event) =>
              setSort({ column: Number(event.target.value), desc: false })
            }
          >
            {columns.map((title, index) => (
              <option key={title} value={index}>
                {title}
              </option>
            ))}
          </select>
        </label>
        <button
          type="button"
          aria-label={
            sort.desc ? "Сортировать по возрастанию" : "Сортировать по убыванию"
          }
          onClick={() =>
            setSort((current) => ({ ...current, desc: !current.desc }))
          }
        >
          <Arrow aria-hidden="true" />
        </button>
      </div>
      <div className="sheet">
        <table role="table" aria-label="Состояние задач">
          <thead role="rowgroup" className="sr-only lg:not-sr-only">
            <tr role="row">
              {columns.map((title, i) => (
                <th
                  key={title}
                  role="columnheader"
                  scope="col"
                  aria-sort={
                    sort.column === i
                      ? sort.desc
                        ? "descending"
                        : "ascending"
                      : undefined
                  }
                >
                  <button
                    type="button"
                    className="hidden lg:inline-flex"
                    onClick={() =>
                      setSort({
                        column: i,
                        desc: sort.column === i && !sort.desc,
                      })
                    }
                  >
                    {title}
                    {sort.column === i && <Arrow aria-hidden="true" />}
                  </button>
                  <span className="lg:hidden">{title}</span>
                </th>
              ))}
            </tr>
          </thead>
          <tbody role="rowgroup">
            {orderJobs(shown, sort.column, sort.desc).map((j) => {
              const r = j.last_run,
                limit = deadline(j),
                open = expanded === j.id,
                url = `/jobs/${encodeURIComponent(j.id)}`;
              const started = r?.started_at ?? r?.finished_at;
              const deadlinePassed = Date.parse(limit.at) < Date.parse(now);
              return (
                <Fragment key={j.id}>
                  <tr
                    role="row"
                    className={open ? "selected" : undefined}
                    data-state={j.state}
                  >
                    <th role="rowheader" scope="row">
                      <div className="task-name">
                        <button
                          type="button"
                          aria-expanded={open}
                          aria-label={`Подробности задачи ${j.name}`}
                          onClick={() => setExpanded(open ? null : j.id)}
                        >
                          <ChevronRight aria-hidden="true" />
                        </button>
                        <Link href={url}>
                          {j.name}
                          <small>{j.id}</small>
                          <small>
                            Успешно за 7 дней ·{" "}
                            {j.weekly_success_percent === undefined
                              ? "—"
                              : `${j.weekly_success_percent.toLocaleString(
                                  "ru-RU",
                                  {
                                    maximumFractionDigits: 1,
                                  },
                                )} %`}
                          </small>
                        </Link>
                      </div>
                    </th>
                    <td
                      role="cell"
                      className={issue(j) ? "problem" : undefined}
                    >
                      <MobileColumnLabel>{columns[1]}</MobileColumnLabel>
                      <StatusBadge state={j.state} />
                      <small className="wrap-anywhere">
                        Машина · {r?.host ?? "—"}
                      </small>
                      {reason(j) && <small>{reason(j)}</small>}
                    </td>
                    <td role="cell">
                      <MobileColumnLabel>{columns[2]}</MobileColumnLabel>
                      {r && started ? (
                        <Link
                          href={`/runs/${encodeURIComponent(r.run_id)}`}
                          title="Открыть запуск"
                        >
                          {!r.started_at && "Завершение · "}
                          <time
                            dateTime={started}
                            title={`${formatTime(started)} UTC`}
                          >
                            {shortTime(started, now)}
                          </time>
                          <small data-state={r.status}>
                            {statusAppearance[r.status].label}
                          </small>
                          {isLateFinish(r) && (
                            <LateMark>Завершено с опозданием</LateMark>
                          )}
                        </Link>
                      ) : (
                        "—"
                      )}
                    </td>
                    <td role="cell">
                      <MobileColumnLabel>{columns[3]}</MobileColumnLabel>
                      {r ? formatRunDuration(r) : "—"}
                    </td>
                    <td role="cell">
                      <MobileColumnLabel>{columns[4]}</MobileColumnLabel>
                      <time
                        dateTime={limit.at}
                        title={`${formatTime(limit.at)} UTC`}
                      >
                        {shortTime(limit.at, now)}
                      </time>
                      <span className="text-muted-foreground text-xs">
                        {" "}
                        · {limit.label.toLowerCase()}
                      </span>
                      <small
                        className="deadline-note"
                        data-state={
                          deadlinePassed ? "start_overdue" : undefined
                        }
                      >
                        {relative(limit.at, now)}
                      </small>
                    </td>
                  </tr>
                  {open && (
                    <tr role="row" className="extra">
                      <td role="cell" colSpan={5}>
                        <div>
                          {r?.message && <p>{r.message}</p>}Интервал{" "}
                          {formatInterval(j.settings.start_interval_seconds)} ·
                          Допуск{" "}
                          {formatInterval(j.settings.start_grace_seconds)} ·
                          Лимит{" "}
                          {formatInterval(j.settings.max_duration_seconds)}
                          <div className="actions">
                            <Link href={url}>Открыть задачу</Link>
                            {r && (
                              <Link
                                href={`/runs/${encodeURIComponent(r.run_id)}`}
                              >
                                Детали запуска
                              </Link>
                            )}
                          </div>
                        </div>
                      </td>
                    </tr>
                  )}
                </Fragment>
              );
            })}
          </tbody>
        </table>
        {!shown.length && (
          <p className="hint p-4" role="status">
            {jobs.length
              ? "По этому запросу задач нет."
              : "Задачи пока не настроены."}
          </p>
        )}
      </div>
    </section>
  );
}
