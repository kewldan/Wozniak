"use client";

import {
  ChevronLeft,
  ChevronRight,
  ChevronsLeft,
  Download,
  LoaderCircle,
} from "lucide-react";
import Link from "next/link";
import { type RefObject, useEffect, useRef, useState } from "react";
import {
  ColumnFilter,
  ColumnHeader,
  FilterSelect,
  ResetButton,
} from "@/components/filter-controls";
import { RowsSkeleton } from "@/components/loading-skeleton";
import {
  isLateFinish,
  LateMark,
  MobileColumnLabel,
  PageMessage,
  RequestError,
  StatusBadge,
} from "@/components/monitoring";
import { Timestamp } from "@/components/timestamp";
import { Button } from "@/components/ui/button";
import type { RunFilters } from "@/lib/api-client";
import { ApiError } from "@/lib/api-error";
import { useJobRuns } from "@/lib/api-hooks";
import type { components } from "@/lib/api-types";
import { formatRunDuration } from "@/lib/format-monitoring";
import { historyCsv } from "@/lib/history-csv";
import { runStatuses, stateLabel } from "@/lib/job-view";
import { formatRunRange, type KnownPages, previousPage } from "@/lib/run-pages";
import {
  firstPage,
  type Patch,
  pageSizes,
  parseRunView,
  resetRunView,
} from "@/lib/url-state";
import { usePrefersReducedMotion } from "@/lib/use-motion";
import { useRememberView, useUrlState } from "@/lib/use-url-state";

type RunPage = components["schemas"]["RunPage"];

export function RunHistory({
  jobId,
  hasJobError,
}: {
  jobId: string;
  hasJobError: boolean;
}) {
  const [params, update] = useUrlState();
  const view = parseRunView(params);
  const { filters, size, from } = view;
  const { data, isCurrent, error, isLoading, mutate, updatedAt } = useJobRuns(
    jobId,
    view,
  );
  const heading = useRef<HTMLHeadingElement>(null);
  const [pages, rememberPage] = useKnownPages(
    JSON.stringify([jobId, filters, size]),
  );
  const showPage = usePageChange(heading, isCurrent);
  useRememberView(`job ${jobId}`);

  const filtered =
    filters.status !== undefined ||
    filters.late !== undefined ||
    filters.order !== undefined;
  const staleCursor =
    error instanceof ApiError && error.code === "invalid_cursor";
  // Rows of another page must not pass for the requested one after a failure.
  const page = data && (isCurrent || !error) ? data : undefined;
  const isEmpty = isCurrent && data?.items.length === 0;
  const busy = isLoading && !isCurrent;
  const previous = previousPage(from, size, pages);

  function open(cursor: string | null, start: number) {
    if (busy) return;
    if (cursor) rememberPage(start, cursor);
    showPage();
    update({ cursor, from: cursor ? String(start) : null }, "push");
  }

  return (
    <section className="space-y-3" aria-labelledby="history-heading">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <h2
          id="history-heading"
          ref={heading}
          tabIndex={-1}
          className="scroll-mt-4"
        >
          История запусков
        </h2>
        <div className="flex flex-wrap items-center gap-2">
          <ResetButton
            onClick={() => update(resetRunView)}
            hidden={!filtered}
          />
          {page && page.items.length > 0 && (
            <ExportHistory jobId={jobId} filters={filters} />
          )}
        </div>
      </div>
      {isLoading && !page && !error && (
        <RowsSkeleton label="Загрузка истории запусков" />
      )}
      {error !== undefined && staleCursor && (
        <div role="alert" className="stale-banner">
          <p className="flex-1">
            Эта страница истории больше недоступна. Откройте историю с начала.
          </p>
          <Button
            type="button"
            variant="outline"
            onClick={() => update(firstPage)}
          >
            В начало
          </Button>
        </div>
      )}
      {error !== undefined && !staleCursor && !hasJobError && (
        <RequestError
          error={error}
          retry={() => mutate()}
          updatedAt={updatedAt}
          stale={isCurrent}
        />
      )}
      {isEmpty && (
        <PageMessage>
          {filtered
            ? "Нет запусков с такими условиями. Измените или сбросьте фильтры."
            : "У этой задачи пока нет запусков."}
        </PageMessage>
      )}
      {page && page.items.length > 0 && (
        <>
          <RunTable page={page} busy={busy} filters={filters} update={update} />
          <Pager
            page={page}
            from={page.from}
            size={size}
            busy={busy}
            canGoBack={previous !== undefined}
            onStart={() => open(null, 1)}
            onBack={() => previous && open(previous.cursor, previous.from)}
            onNext={() =>
              page.next_cursor &&
              open(page.next_cursor, page.from === null ? 0 : page.from + size)
            }
            onSize={(value) =>
              update({
                ...firstPage,
                size: value === pageSizes[0] ? null : String(value),
              })
            }
          />
        </>
      )}
    </section>
  );
}

const storageKey = "wozniak-history-pages";

/** Survives a reload, so that "Назад" keeps working there. */
function useKnownPages(scope: string) {
  const [stored, setStored] = useState<{ scope: string; pages: KnownPages }>({
    scope,
    pages: {},
  });
  useEffect(() => {
    try {
      const saved = JSON.parse(sessionStorage.getItem(storageKey) ?? "null");
      setStored(
        saved?.scope === scope && typeof saved.pages === "object"
          ? { scope, pages: saved.pages }
          : { scope, pages: {} },
      );
    } catch {
      setStored({ scope, pages: {} });
    }
  }, [scope]);
  const pages = stored.scope === scope ? stored.pages : {};

  function remember(from: number, cursor: string) {
    const next = { scope, pages: { ...pages, [from]: cursor } };
    setStored(next);
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(next));
    } catch {
      // Without storage the pages are known until a reload.
    }
  }
  return [pages, remember] as const;
}

/** Returns to the top of the history once the requested page is on screen. */
function usePageChange(
  heading: RefObject<HTMLHeadingElement | null>,
  isCurrent: boolean,
) {
  const reducedMotion = usePrefersReducedMotion();
  const [requested, setRequested] = useState(false);
  const left = useRef(false);
  useEffect(() => {
    if (!requested) return;
    // The address changes in a transition, a moment after the click.
    if (!isCurrent) left.current = true;
    else if (left.current) {
      left.current = false;
      setRequested(false);
      const target = heading.current;
      target?.focus({ preventScroll: true });
      if (target && target.getBoundingClientRect().top < 0)
        target.scrollIntoView({ behavior: reducedMotion ? "auto" : "smooth" });
    }
  }, [requested, isCurrent, heading, reducedMotion]);
  return () => setRequested(true);
}

function Pager({
  page,
  from,
  size,
  busy,
  canGoBack,
  onStart,
  onBack,
  onNext,
  onSize,
}: {
  page: RunPage;
  from: number | null;
  size: number;
  busy: boolean;
  canGoBack: boolean;
  onStart: () => void;
  onBack: () => void;
  onNext: () => void;
  onSize: (size: number) => void;
}) {
  const isLast = page.next_cursor === null;
  const range = formatRunRange(from, page.items.length, isLast);
  if (from === 1 && isLast && page.items.length <= pageSizes[0]) {
    return <p className="hint">{range}</p>;
  }
  return (
    <nav aria-label="Страницы истории" className="pager">
      <p role="status" className="pager-range">
        {range ?? "Страница из ссылки"}
      </p>
      <FilterSelect
        label="На странице"
        value={String(size)}
        options={pageSizes.map((value) => ({
          value: String(value),
          label: String(value),
        }))}
        onChange={(value) => onSize(Number(value))}
      />
      <div className="pager-buttons">
        {from !== 1 && (
          <PagerButton disabled={busy} onClick={onStart}>
            <ChevronsLeft aria-hidden />В начало
          </PagerButton>
        )}
        <PagerButton disabled={busy || !canGoBack} onClick={onBack}>
          <ChevronLeft aria-hidden />
          Назад
        </PagerButton>
        <PagerButton disabled={busy || isLast} onClick={onNext}>
          Дальше
          <ChevronRight aria-hidden />
        </PagerButton>
      </div>
    </nav>
  );
}

/** Stays focusable when disabled, so that keyboard focus is not lost. */
function PagerButton({
  disabled,
  onClick,
  children,
}: {
  disabled: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <Button
      type="button"
      variant="outline"
      aria-disabled={disabled}
      onClick={disabled ? undefined : onClick}
    >
      {children}
    </Button>
  );
}

function RunTable({
  page,
  busy,
  filters,
  update,
}: {
  page: RunPage;
  busy: boolean;
  filters: RunFilters;
  update: (patch: Patch) => void;
}) {
  const oldest = filters.order === "oldest";
  return (
    <div className="history" aria-busy={busy}>
      <table role="table" aria-labelledby="history-heading">
        <thead role="rowgroup">
          <tr role="row">
            <th
              role="columnheader"
              scope="col"
              aria-sort={oldest ? "ascending" : "descending"}
            >
              <ColumnHeader
                label="Старт"
                active
                desc={!oldest}
                onSort={() =>
                  update({
                    ...firstPage,
                    order: oldest ? null : "oldest",
                  })
                }
              />
            </th>
            <th role="columnheader" scope="col">
              <ColumnHeader
                label="Результат"
                active={false}
                desc={false}
                filters={
                  <ColumnFilter
                    column="Результат"
                    value={filters.status ?? "all"}
                    options={[
                      { value: "all", label: "Любой" },
                      ...runStatuses.map((value) => ({
                        value,
                        label: stateLabel(value),
                      })),
                    ]}
                    onChange={(value) =>
                      update({
                        ...firstPage,
                        status: value === "all" ? null : value,
                      })
                    }
                  />
                }
              />
            </th>
            <th role="columnheader" scope="col">
              <ColumnHeader
                label="Завершение"
                active={false}
                desc={false}
                filters={
                  <ColumnFilter
                    column="Срок завершения"
                    value={
                      filters.late === undefined ? "all" : String(filters.late)
                    }
                    options={[
                      { value: "all", label: "Любой" },
                      { value: "true", label: "Нарушен" },
                      { value: "false", label: "Не нарушен" },
                    ]}
                    onChange={(value) =>
                      update({
                        ...firstPage,
                        late: value === "all" ? null : value,
                      })
                    }
                  />
                }
              />
            </th>
            <th role="columnheader" scope="col">
              Длительность
            </th>
            <th role="columnheader" scope="col">
              Код выхода
            </th>
            <th role="columnheader" scope="col">
              Машина
            </th>
            <th role="columnheader" scope="col">
              Пояснение
            </th>
          </tr>
        </thead>
        <tbody role="rowgroup">
          {page.items.map((run) => (
            <tr role="row" key={run.run_id}>
              <th role="rowheader" scope="row">
                <Link
                  href={`/runs/${encodeURIComponent(run.run_id)}`}
                  className="touch-target text-link font-semibold tabular-nums hover:underline"
                >
                  {run.started_at ? (
                    <Timestamp value={run.started_at} />
                  ) : (
                    "Старт не получен"
                  )}
                </Link>
              </th>
              <td role="cell">
                <StatusBadge state={run.status} />
                {isLateFinish(run) && (
                  <div>
                    <LateMark>С опозданием</LateMark>
                  </div>
                )}
              </td>
              <td role="cell">
                <MobileColumnLabel>Завершение</MobileColumnLabel>
                <Timestamp value={run.finished_at} />
              </td>
              <td role="cell">
                <MobileColumnLabel>Длительность</MobileColumnLabel>
                {formatRunDuration(run)}
                {run.duration_ms !== null &&
                  page.median_duration_ms !== undefined &&
                  page.median_duration_ms > 0 &&
                  run.duration_ms >= 3 * page.median_duration_ms && (
                    <div title="Длительность не менее чем втрое превышает медиану задачи">
                      <LateMark>Аномально долго</LateMark>
                    </div>
                  )}
              </td>
              <td role="cell">
                <MobileColumnLabel>Код выхода</MobileColumnLabel>
                {run.exit_code ?? "—"}
              </td>
              <td role="cell" className="wrap-anywhere">
                <MobileColumnLabel>Машина</MobileColumnLabel>
                {run.host ?? "—"}
              </td>
              <td
                role="cell"
                data-empty={!run.message || undefined}
                className="text-muted-foreground wrap-anywhere"
              >
                {run.message ? (
                  <span className="line-clamp-3" title={run.message}>
                    {run.message}
                  </span>
                ) : (
                  "—"
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function ExportHistory({
  jobId,
  filters,
}: {
  jobId: string;
  filters: RunFilters;
}) {
  const [state, setState] = useState<"idle" | "loading" | "error">("idle");
  const [loaded, setLoaded] = useState(0);
  const request = useRef<AbortController>(null);
  const selected = filters.status !== undefined || filters.late !== undefined;

  useEffect(
    () => () => {
      request.current?.abort();
      setState("idle");
    },
    [],
  );

  async function download() {
    const controller = new AbortController();
    request.current = controller;
    setLoaded(0);
    setState("loading");
    try {
      const file = await historyCsv(jobId, {
        filters,
        signal: controller.signal,
        onProgress: setLoaded,
      });
      const link = document.createElement("a");
      link.href = URL.createObjectURL(file);
      link.download = `runs-${jobId}${selected ? "-filtered" : ""}.csv`;
      setTimeout(() => URL.revokeObjectURL(link.href), 30000);
      link.click();
      setState("idle");
    } catch {
      if (!controller.signal.aborted) setState("error");
    }
  }

  return (
    <div className="export-history">
      <Button
        type="button"
        variant="outline"
        aria-disabled={state === "loading"}
        onClick={state === "loading" ? undefined : download}
      >
        {state === "loading" ? (
          <LoaderCircle aria-hidden className="motion-safe:animate-spin" />
        ) : (
          <Download aria-hidden />
        )}
        {selected ? "Скачать отобранные (CSV)" : "Скачать всю историю (CSV)"}
      </Button>
      <p role="status" className="text-muted-foreground text-sm">
        {state === "loading" &&
          (loaded > 0 ? `Получено записей: ${loaded}…` : "Подготавливаем CSV…")}
      </p>
      {state === "error" && (
        <p role="alert" className="text-sm text-(--failure)">
          Не удалось скачать историю. Повторите попытку.
        </p>
      )}
    </div>
  );
}
