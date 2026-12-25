"use client";

import { useId } from "react";
import {
  Area,
  Bar,
  CartesianGrid,
  Cell,
  ComposedChart,
  XAxis,
  YAxis,
} from "recharts";
import { chartTooltip } from "@/components/chart-tooltip";
import { useTimePreferences } from "@/components/display-settings";
import { ChartSkeleton } from "@/components/loading-skeleton";
import { PageMessage, RequestError } from "@/components/monitoring";
import {
  type ChartConfig,
  ChartContainer,
  ChartTooltip,
} from "@/components/ui/chart";
import { useJobTrend, useRunMetrics } from "@/lib/api-hooks";
import {
  formatAxisTime,
  formatDuration,
  formatTimestamp,
} from "@/lib/format-monitoring";
import { stateLabel } from "@/lib/job-view";
import { useServerNow } from "@/lib/server-clock";
import { useInitialAnimation } from "@/lib/use-motion";

const chartHeight = 176;
const chartGrid = "metrics grid min-w-0 md:grid-cols-2";
const bytesPerMiB = 1024 ** 2;
const axisNumber = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 3 });
const formatMemory = (value: number) => `${axisNumber.format(value)} МиБ`;
const memoryColor = "var(--chart-2)";

type Outcome = "succeeded" | "late" | "failed";
type Point = {
  x: number;
  value: number | null;
  outcome?: Outcome;
  /** Wording of the outcome for the tooltip. */
  note?: string;
};

const outcomes: Record<Outcome, { label: string; color: string }> = {
  succeeded: { label: "Успешно", color: "var(--success)" },
  late: { label: "Успешно с опозданием", color: "var(--warning)" },
  failed: { label: "Ошибка", color: "var(--failure)" },
};

/** Long durations are read in minutes or hours, not in thousands of seconds. */
function durationScale(milliseconds: number) {
  if (milliseconds >= 7_200_000) return { unit: "Часы", size: 3_600_000 };
  if (milliseconds >= 120_000) return { unit: "Минуты", size: 60_000 };
  return { unit: "Секунды", size: 1_000 };
}

export function RunMetricsCharts({
  runId,
  finished,
  parentFailed,
}: {
  runId: string;
  finished: boolean;
  parentFailed: boolean;
}) {
  const { data, error, isLoading, mutate, updatedAt } = useRunMetrics(
    runId,
    finished,
  );
  const samples = data?.samples ?? [];

  return (
    <section className="space-y-3">
      <h2 className="sr-only">Нагрузка во время запуска</h2>
      {isLoading && !data && !error && (
        <ChartSkeleton label="Загрузка метрик" />
      )}
      {error !== undefined && !parentFailed && (
        <RequestError
          error={error}
          retry={() => mutate()}
          updatedAt={updatedAt}
          stale={!!data}
        />
      )}
      {data &&
        (samples.length === 0 ? (
          <PageMessage>
            Для этого запуска нет замеров CPU и памяти по времени.
            {data.peak_rss_bytes !== null && (
              <>
                {" "}
                Пиковая память —{" "}
                {axisNumber.format(data.peak_rss_bytes / bytesPerMiB)} МиБ.
              </>
            )}
          </PageMessage>
        ) : (
          <div className={chartGrid}>
            <MetricChart
              title="Нагрузка CPU"
              unit="% одного ядра"
              xLabel="Время от старта"
              points={samples.map((sample) => ({
                x: sample.offset_ms,
                value: sample.cpu_percent,
              }))}
              formatTick={formatDuration}
              formatValue={(value) => `${axisNumber.format(value)} %`}
              elapsedTime
            />
            <MetricChart
              title="Память (RSS)"
              peakValue={
                data.peak_rss_bytes === null
                  ? undefined
                  : data.peak_rss_bytes / bytesPerMiB
              }
              unit="МиБ"
              xLabel="Время от старта"
              points={samples.map((sample) => ({
                x: sample.offset_ms,
                value: sample.rss_bytes / bytesPerMiB,
              }))}
              formatTick={formatDuration}
              formatValue={formatMemory}
              color={memoryColor}
              elapsedTime
            />
          </div>
        ))}
      {samples.length > 0 && (
        <p className="hint">
          Замеров: {samples.length}.{" "}
          {data?.sample_interval_ms != null &&
            `Интервал: ${formatDuration(data.sample_interval_ms)}. `}
          {samples.some((sample) => sample.cpu_percent > 100) &&
            "CPU выше 100 % означает, что процесс использовал больше одного ядра."}
        </p>
      )}
    </section>
  );
}

export function JobTrendCharts({
  jobId,
  parentFailed,
}: {
  jobId: string;
  parentFailed: boolean;
}) {
  const { timeZone } = useTimePreferences();
  const now = useServerNow();
  const { data, error, isLoading, mutate, updatedAt } = useJobTrend(jobId);
  const items = data?.items ?? [];
  const newest = items.at(-1)?.finished_at;
  const memoryPoints = items.map((run, x) => ({
    x,
    value:
      run.peak_rss_bytes === null ? null : run.peak_rss_bytes / bytesPerMiB,
  }));
  const hasMemory = memoryPoints.some((point) => point.value !== null);
  const hasMissingMemory = memoryPoints.some((point) => point.value === null);

  const longest = Math.max(0, ...items.map((run) => run.duration_ms));
  const scale = durationScale(longest);

  function formatTick(index: number) {
    const date = items[index]?.finished_at;
    return date && newest ? formatAxisTime(date, newest, timeZone) : "";
  }

  function formatLabel(index: number) {
    const date = items[index]?.finished_at;
    if (!date) return "";
    return formatTimestamp(date, now, timeZone).full;
  }

  return (
    <section className="space-y-3">
      <h2 className="sr-only">Тренды по запускам</h2>
      {isLoading && !data && !error && (
        <ChartSkeleton label="Загрузка трендов" />
      )}
      {error !== undefined && !parentFailed && (
        <RequestError
          error={error}
          retry={() => mutate()}
          updatedAt={updatedAt}
          stale={!!data}
        />
      )}
      {data && !items.length && (
        <PageMessage>Завершённых запусков пока нет.</PageMessage>
      )}
      {items.length > 0 && (
        <div className={chartGrid}>
          <MetricChart
            title="Длительность"
            unit={scale.unit}
            xLabel="Завершение"
            points={items.map((run, x) => ({
              x,
              value: run.duration_ms / scale.size,
              outcome:
                run.status === "failed"
                  ? "failed"
                  : run.late
                    ? "late"
                    : "succeeded",
              note:
                run.status === "failed"
                  ? `${stateLabel(run.status)}, код ${run.exit_code}${run.late ? ", с опозданием" : ""}`
                  : undefined,
            }))}
            formatTick={formatTick}
            formatLabel={formatLabel}
            formatValue={(value) => formatDuration(value * scale.size)}
          />
          {hasMemory ? (
            <MetricChart
              title="Пиковая память"
              unit="МиБ"
              xLabel="Завершение"
              points={memoryPoints}
              formatTick={formatTick}
              formatLabel={formatLabel}
              formatValue={formatMemory}
              color={memoryColor}
              note={
                hasMissingMemory
                  ? "Часть запусков без замеров памяти."
                  : undefined
              }
            />
          ) : (
            <div className="min-w-0 p-5">
              <h3 className="text-lg font-bold">Пиковая память</h3>
              <p className="text-muted-foreground mt-2 text-sm">
                За эти запуски нет замеров памяти.
              </p>
            </div>
          )}
        </div>
      )}
    </section>
  );
}

function MetricChart({
  title,
  unit,
  xLabel,
  points,
  formatTick,
  formatLabel = formatTick,
  formatValue,
  color = "var(--primary)",
  elapsedTime = false,
  note,
  peakValue,
}: {
  title: string;
  unit: string;
  xLabel: string;
  points: Point[];
  formatTick: (value: number) => string;
  formatLabel?: (value: number) => string;
  formatValue: (value: number) => string;
  color?: string;
  elapsedTime?: boolean;
  note?: string;
  peakValue?: number;
}) {
  const peak =
    peakValue ?? points.reduce((max, p) => Math.max(max, p.value ?? 0), 0);
  const showDots = points.length <= 40;
  const animate = useInitialAnimation(700);
  const present = (Object.keys(outcomes) as Outcome[]).filter((outcome) =>
    points.some((point) => point.outcome === outcome),
  );
  const hatch = `failed-${useId().replaceAll(":", "")}`;
  const config: ChartConfig = { value: { label: title, color } };

  return (
    <figure className="min-w-0 p-5">
      <figcaption className="mb-3 flex flex-wrap items-baseline gap-x-2">
        <span className="text-lg font-bold">{title}</span>
        <span className="ml-auto text-sm font-bold" style={{ color }}>
          {elapsedTime ? "Пик" : "Максимум"} {formatValue(peak)}
        </span>
        <span className="text-muted-foreground w-full text-xs">{unit}</span>
      </figcaption>
      <ChartContainer config={config} className="aspect-auto h-44 w-full">
        <ComposedChart
          data={points}
          aria-label={`${title}, ${unit}. ${xLabel}.`}
          margin={{ top: 8, right: 14, bottom: 0, left: 0 }}
        >
          <defs>
            <pattern
              id={hatch}
              width="6"
              height="6"
              patternUnits="userSpaceOnUse"
              patternTransform="rotate(45)"
            >
              <rect width="6" height="6" fill="var(--failure)" />
              <rect width="2" height="6" fill="var(--card)" opacity="0.55" />
            </pattern>
          </defs>
          <CartesianGrid stroke="var(--border)" vertical={false} />
          <XAxis
            dataKey="x"
            type={elapsedTime ? "number" : "category"}
            domain={
              elapsedTime
                ? [0, Math.max(1000, points.at(-1)?.x ?? 0)]
                : undefined
            }
            tickFormatter={formatTick}
            tick={{ fill: "var(--muted-foreground)", fontSize: 11 }}
            tickLine={false}
            axisLine={false}
            minTickGap={32}
            padding={{ left: 8, right: 8 }}
          />
          <YAxis
            width="auto"
            domain={[0, "auto"]}
            tickCount={5}
            tickFormatter={(value: number) => axisNumber.format(value)}
            tick={{ fill: "var(--muted-foreground)", fontSize: 11 }}
            tickLine={false}
            axisLine={false}
          />
          <ChartTooltip
            {...chartTooltip<Point>(
              chartHeight,
              ({ x, value, outcome, note }) => ({
                label: formatLabel(x),
                value: value === null ? "нет замера" : formatValue(value),
                note: note ?? (outcome && outcomes[outcome].label),
              }),
            )}
            cursor={
              elapsedTime
                ? { stroke: "var(--border)" }
                : { fill: "var(--muted)" }
            }
          />
          {elapsedTime ? (
            <Area
              fill={color}
              fillOpacity={0.07}
              dataKey="value"
              name={title}
              stroke={color}
              strokeWidth={2}
              dot={showDots ? { r: 2.5, fill: color, strokeWidth: 0 } : false}
              activeDot={{ r: 5, stroke: "var(--card)", strokeWidth: 2 }}
              connectNulls={false}
              isAnimationActive={animate}
              animationDuration={550}
              animationEasing="ease-out"
            />
          ) : (
            <Bar
              name={title}
              dataKey="value"
              fill={color}
              maxBarSize={24}
              radius={[3, 3, 0, 0]}
              isAnimationActive={animate}
              animationDuration={500}
              animationEasing="ease-out"
              activeBar={{ stroke: "var(--foreground)", strokeWidth: 2 }}
            >
              {points.map(({ x, outcome }) => (
                <Cell
                  key={x}
                  fill={
                    outcome === "failed"
                      ? `url(#${hatch})`
                      : outcome
                        ? outcomes[outcome].color
                        : color
                  }
                />
              ))}
            </Bar>
          )}
        </ComposedChart>
      </ChartContainer>
      <p className="text-muted-foreground text-center text-xs">{xLabel}</p>
      {present.length > 0 && (
        <ul className="text-muted-foreground mt-2 flex flex-wrap justify-center gap-x-4 gap-y-1 text-xs">
          {present.map((outcome) => (
            <li key={outcome} className="flex items-center gap-1.5">
              <span
                aria-hidden="true"
                className={`size-2.5 rounded-[2px] ${outcome === "failed" ? "failed-swatch" : ""}`}
                style={
                  outcome === "failed"
                    ? undefined
                    : { backgroundColor: outcomes[outcome].color }
                }
              />
              {outcomes[outcome].label}:{" "}
              {points.filter((point) => point.outcome === outcome).length}
            </li>
          ))}
        </ul>
      )}
      {note && <p className="text-muted-foreground mt-2 text-xs">{note}</p>}
    </figure>
  );
}
