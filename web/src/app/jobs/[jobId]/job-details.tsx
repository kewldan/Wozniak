"use client";

import dynamic from "next/dynamic";
import Link from "next/link";
import { BackLink } from "@/components/back-link";
import { CopyIdentifier } from "@/components/copy-identifier";
import { ChartSkeleton, DetailSkeleton } from "@/components/loading-skeleton";
import {
  Advice,
  isLateFinish,
  LateMark,
  RequestError,
  StatusBadge,
} from "@/components/monitoring";
import { StatusPage } from "@/components/status-page";
import { JobDeadline } from "@/components/timestamp";
import { ApiError } from "@/lib/api-error";
import { backgroundInterval, useJob, useJobs } from "@/lib/api-hooks";
import { formatInterval } from "@/lib/format-monitoring";
import { advice } from "@/lib/job-view";
import { useDocumentTitle } from "@/lib/use-url-state";
import { RunHistory } from "./run-history";

const JobTrendCharts = dynamic(
  () => import("@/components/metric-charts").then((m) => m.JobTrendCharts),
  { ssr: false, loading: () => <ChartSkeleton label="Загрузка трендов" /> },
);

export function JobDetails({ jobId }: { jobId: string }) {
  const { data: job, error, isLoading, mutate, updatedAt } = useJob(jobId);
  // Job answers carry no server time; the list keeps the clock exact.
  useJobs(backgroundInterval);
  const missing = error instanceof ApiError && error.code === "not_found";
  useDocumentTitle(missing ? "Задача не найдена" : job?.name);

  if (missing) {
    return (
      <StatusPage
        code="404"
        title="Задача не найдена"
        role="alert"
        actions={
          <>
            <Link href="/" className="open-run">
              К списку задач
            </Link>
            <button
              type="button"
              className="touch-target text-link font-semibold hover:underline"
              onClick={() => mutate()}
            >
              Проверить ещё раз
            </button>
          </>
        }
      >
        <p>
          Задачи с ID <code>{jobId}</code> нет в конфигурации сервера. Возможно,
          её удалили или переименовали.
        </p>
      </StatusPage>
    );
  }

  const run = job?.last_run;
  return (
    <article className="run-page space-y-7" data-stale={!!error || undefined}>
      <BackLink view="list" fallback="/">
        К задачам
      </BackLink>
      {isLoading && !job && !error && (
        <DetailSkeleton kind="job" showBack={false} />
      )}
      {error !== undefined && (
        <RequestError
          error={error}
          retry={() => mutate()}
          updatedAt={updatedAt}
          stale={!!job}
          heading="h1"
        />
      )}
      {job && (
        <div className="motion-enter space-y-7">
          <div className="detail-heading">
            <div>
              <h1>{job.name}</h1>
              <p className="identifier">
                <CopyIdentifier value={job.id} label="ID задачи" />
              </p>
            </div>
            <div>
              <StatusBadge state={job.state} />
              <p className="hint">
                <JobDeadline job={job} />
              </p>
              {isLateFinish(job.last_run) && (
                <LateMark>Последний запуск завершён с опозданием</LateMark>
              )}
            </div>
          </div>
          <Advice>
            {advice(job.state, {
              jobId: job.id,
              host: run?.host,
              code: run?.exit_code,
            })}
          </Advice>
          <JobTrendCharts jobId={jobId} parentFailed={!!error} />
          <section className="space-y-3">
            <h2>Параметры задачи</h2>
            <dl className="job-settings">
              <div>
                <dt>Интервал запуска</dt>
                <dd>{formatInterval(job.settings.start_interval_seconds)}</dd>
              </div>
              <div>
                <dt>Допустимая длительность</dt>
                <dd>{formatInterval(job.settings.max_duration_seconds)}</dd>
              </div>
              <div>
                <dt>Запас на старт</dt>
                <dd>{formatInterval(job.settings.start_grace_seconds)}</dd>
              </div>
              <div>
                <dt>Запас на завершение</dt>
                <dd>
                  {job.settings.finish_grace_seconds == null
                    ? "—"
                    : formatInterval(job.settings.finish_grace_seconds)}
                </dd>
              </div>
            </dl>
          </section>
          <RunHistory jobId={jobId} hasJobError={!!error} />
        </div>
      )}
    </article>
  );
}
