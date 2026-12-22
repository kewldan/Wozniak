"use client";

import {
  Area,
  Bar,
  CartesianGrid,
  ComposedChart,
  XAxis,
  YAxis,
} from "recharts";
import { useTimePreferences } from "@/components/display-settings";
import { ChartSkeleton } from "@/components/loading-skeleton";
import { PageMessage, RequestError } from "@/components/monitoring";
import {
  type ChartConfig,
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
} from "@/components/ui/chart";
import { useJobTrend, useRunMetrics } from "@/lib/api-hooks";
import {
  formatCompactTime,
  formatDuration,
  formatInterval,
  formatTimestamp,
} from "@/lib/format-monitoring";
import { useInitialAnimation } from "@/lib/use-motion";

const chartGrid = "metrics grid min-w-0 md:grid-cols-2";
const bytesPerMiB = 1024 ** 2;
const axisNumber = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 3 });
const memoryColor = "var(--chart-2)";

type Point = { fill?: string; x: number; value: number | null };

export function RunMetricsCharts({
  runId,
  parentFailed,
}: {
  runId: string;
  parentFailed: boolean;
}) {
  const { data, error, isLoading, mutate } = useRunMetrics(runId);
  const samples = data?.samples ?? [];

  return (
    <section className="space-y-3">
      <h2 className="sr-only">Нагрузка во время запуска</h2>
      {isLoading && !data && !error && (
        <ChartSkeleton label="Загрузка метрик" />
      )}
      {error && !parentFailed && (
        <RequestError error={error} retry={() => mutate()} stale={!!data} />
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
  now,
}: {
  jobId: string;
  parentFailed: boolean;
  now?: string;
}) {
  const preferences = useTimePreferences();
  const { data, error, isLoading, mutate } = useJobTrend(jobId);
  const items = data?.items ?? [];
  const newest = items.at(-1)?.finished_at;
  const memoryPoints = items.map((run, x) => ({
    x,
    value:
      run.peak_rss_bytes === null ? null : run.peak_rss_bytes / bytesPerMiB,
  }));
  const hasMemory = memoryPoints.some((point) => point.value !== null);
  const hasMissingMemory = memoryPoints.some((point) => point.value === null);

  function formatTick(index: number) {
    const date = items[index]?.finished_at;
    return date && newest
      ? formatCompactTime(date, newest, preferences.timeZone)
      : "";
  }

  function formatLabel(index: number) {
    const date = items[index]?.finished_at;
    if (!date) return "";
    const { text, alternate } = formatTimestamp(date, now, preferences);
    return `${text} · ${alternate}`;
  }

  return (
    <section className="space-y-3">
      <h2 className="sr-only">Тренды по запускам</h2>
      {isLoading && !data && !error && (
        <ChartSkeleton label="Загрузка трендов" />
      )}
      {error && !parentFailed && (
        <RequestError error={error} retry={() => mutate()} stale={!!data} />
      )}
      {data && !items.length && (
        <PageMessage>Завершённых запусков пока нет.</PageMessage>
      )}
      {items.length > 0 && (
        <div className={chartGrid}>
          <MetricChart
            title="Длительность"
            unit="с"
            xLabel="Завершение"
            points={items.map((run, x) => ({
              x,
              value: run.duration_ms / 1000,
              fill: run.late ? "var(--warning)" : "var(--primary)",
            }))}
            formatTick={formatTick}
            formatLabel={formatLabel}
          />
          {hasMemory ? (
            <MetricChart
              title="Пиковая память"
              unit="МиБ"
              xLabel="Завершение"
              points={memoryPoints}
              formatTick={formatTick}
              formatLabel={formatLabel}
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
  color?: string;
  elapsedTime?: boolean;
  note?: string;
  peakValue?: number;
}) {
  const peak =
    peakValue ?? points.reduce((max, p) => Math.max(max, p.value ?? 0), 0);
  const showDots = points.length <= 40;
  const animate = useInitialAnimation(700);
  const config: ChartConfig = { value: { label: title, color } };

  return (
    <figure className="min-w-0 p-5">
      <figcaption className="mb-3 flex flex-wrap items-baseline gap-x-2">
        <span className="text-lg font-bold">{title}</span>
        <span className="ml-auto text-sm font-bold" style={{ color }}>
          {elapsedTime ? "Пик" : "Максимум"}{" "}
          {unit === "с" && peak >= 60
            ? formatInterval(Math.round(peak))
            : `${axisNumber.format(peak)} ${unit === "% одного ядра" ? "%" : unit}`}
        </span>
        <span className="text-muted-foreground w-full text-xs">
          {unit === "с" ? "Секунды" : unit}
        </span>
      </figcaption>
      <ChartContainer config={config} className="aspect-auto h-44 w-full">
        <ComposedChart
          data={points}
          title={`${title}, ${unit}. ${xLabel}.`}
          margin={{ top: 8, right: 14, bottom: 0, left: 0 }}
        >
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
            cursor={
              elapsedTime
                ? { stroke: "var(--border)" }
                : { fill: "var(--muted)" }
            }
            isAnimationActive={false}
            content={
              <ChartTooltipContent
                labelFormatter={(_label, payload) => {
                  const point = payload?.[0]?.payload as Point | undefined;
                  return point ? formatLabel(point.x) : "";
                }}
                formatter={(value, name, item) => (
                  <>
                    <div
                      className="h-2.5 w-2.5 shrink-0 rounded-[2px]"
                      style={{
                        backgroundColor: item?.payload?.fill ?? color,
                      }}
                    />
                    <div className="flex flex-1 items-center justify-between leading-none">
                      <span className="text-muted-foreground">
                        {String(name)}
                      </span>
                      <span className="text-foreground font-mono font-medium tabular-nums">
                        {typeof value === "number"
                          ? `${axisNumber.format(value)} ${unit}`
                          : "—"}
                      </span>
                    </div>
                  </>
                )}
              />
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
              activeDot={{ r: 4 }}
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
            />
          )}
        </ComposedChart>
      </ChartContainer>
      <p className="text-muted-foreground text-center text-xs">{xLabel}</p>
      {note && <p className="text-muted-foreground mt-2 text-xs">{note}</p>}
    </figure>
  );
}
