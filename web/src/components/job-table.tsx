import { Select } from "@base-ui/react/select";
import {
  ArrowDown,
  ArrowUp,
  Check,
  ChevronRight,
  ChevronsUpDown,
} from "lucide-react";
import Link from "next/link";
import { Fragment, type ReactNode, useState } from "react";
import { formatInterval, formatRunDuration } from "@/lib/format-monitoring";
import {
  columns,
  deadline,
  issue,
  type Job,
  orderJobs,
  reason,
} from "@/lib/job-view";
import {
  isLateFinish,
  LateMark,
  MobileColumnLabel,
  StatusBadge,
  statusAppearance,
} from "./monitoring";

import { Timestamp } from "./timestamp";

const sortOptions = columns.map((label, value) => ({ label, value }));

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
    <section className="job-table motion-enter">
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
        <Select.Root
          items={sortOptions}
          value={sort.column}
          onValueChange={(column) => {
            if (column !== null) setSort({ column, desc: false });
          }}
          modal={false}
        >
          <Select.Label>Сортировка</Select.Label>
          <Select.Trigger className="mobile-sort-select">
            <Select.Value />
            <Select.Icon>
              <ChevronsUpDown aria-hidden />
            </Select.Icon>
          </Select.Trigger>
          <Select.Portal>
            <Select.Positioner
              alignItemWithTrigger={false}
              sideOffset={4}
              className="z-50"
            >
              <Select.Popup className="bg-popover text-popover-foreground border-border min-w-[var(--anchor-width)] rounded-lg border p-1 shadow-lg">
                <Select.List>
                  {sortOptions.map(({ label, value }) => (
                    <Select.Item
                      key={value}
                      value={value}
                      className="data-highlighted:bg-muted grid cursor-pointer grid-cols-[1rem_1fr] items-center gap-2 rounded-md p-2 text-sm"
                    >
                      <span className="size-4">
                        <Select.ItemIndicator>
                          <Check aria-hidden className="size-4" />
                        </Select.ItemIndicator>
                      </span>
                      <Select.ItemText>{label}</Select.ItemText>
                    </Select.Item>
                  ))}
                </Select.List>
              </Select.Popup>
            </Select.Positioner>
          </Select.Portal>
        </Select.Root>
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
            {orderJobs(shown, sort.column, sort.desc).map((j, index) => {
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
                    className={`motion-fade${open ? "selected" : ""}`}
                    style={{
                      animationDelay: `${Math.min(index, 8) * 20}ms`,
                    }}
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
                          <Timestamp value={started} now={now} />
                          <small data-state={r.status}>
                            {statusAppearance[r.status].label}
                          </small>
                          {isLateFinish(r) && <LateMark>С опозданием</LateMark>}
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
                      <span
                        className="deadline-note"
                        data-state={
                          deadlinePassed ? "start_overdue" : undefined
                        }
                      >
                        <Timestamp value={limit.at} now={now} />
                      </span>
                      <span className="text-muted-foreground text-xs">
                        {" "}
                        · {limit.label.toLowerCase()}
                      </span>
                    </td>
                  </tr>
                  {open && (
                    <tr role="row" className="extra motion-fade">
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
