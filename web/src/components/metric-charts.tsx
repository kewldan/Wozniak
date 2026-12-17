"use client";

import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { PageMessage, RequestError } from "@/components/monitoring";
import { useJobTrend, useRunMetrics } from "@/lib/api-hooks";
import {
  formatCompactTime,
  formatDuration,
  formatTime,
} from "@/lib/format-monitoring";

const chartGrid = "grid min-w-0 gap-3 md:grid-cols-2";
const bytesPerMiB = 1024 ** 2;
const axisNumber = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 3 });
const memoryColor = "var(--chart-2)";

type Point = { x: number; value: number | null };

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
      <h2 className="text-lg font-semibold">Нагрузка во время запуска</h2>
      {isLoading && !data && <PageMessage>Загрузка метрик…</PageMessage>}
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
              title="CPU"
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
              title="Память"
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
    return date && newest ? formatCompactTime(date, newest) : "";
  }

  function formatLabel(index: number) {
    const date = items[index]?.finished_at;
    return date ? `${formatTime(date)} UTC` : "";
  }

  return (
    <section className="space-y-3">
      <h2 className="text-lg font-semibold">Тренды по запускам</h2>
      {isLoading && !data && <PageMessage>Загрузка трендов…</PageMessage>}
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
            xLabel="Завершение (UTC)"
            points={items.map((run, x) => ({
              x,
              value: run.duration_ms / 1000,
            }))}
            formatTick={formatTick}
            formatLabel={formatLabel}
          />
          {hasMemory ? (
            <MetricChart
              title="Пиковая память"
              unit="МиБ"
              xLabel="Завершение (UTC)"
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
            <div className="bg-card rounded-xl border p-4">
              <h3 className="font-medium">Пиковая память</h3>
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
}) {
  const showDots = !elapsedTime || points.length === 1;

  return (
    <figure className="bg-card min-w-0 rounded-xl border p-4">
      <figcaption className="mb-3 flex flex-wrap items-baseline gap-x-2">
        <span className="font-medium">{title}</span>
        <span className="text-muted-foreground text-xs">{unit}</span>
      </figcaption>
      <div className="h-52">
        <ResponsiveContainer width="100%" height="100%" minWidth={0}>
          <LineChart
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
            <Tooltip
              labelFormatter={(label) => formatLabel(Number(label))}
              formatter={(value) =>
                typeof value === "number"
                  ? `${axisNumber.format(value)} ${unit}`
                  : "—"
              }
              cursor={{ stroke: "var(--border)" }}
              contentStyle={{
                backgroundColor: "var(--popover)",
                color: "var(--popover-foreground)",
                borderColor: "var(--border)",
                borderRadius: "var(--radius)",
                fontSize: 12,
              }}
              itemStyle={{ color: "var(--popover-foreground)" }}
              isAnimationActive={false}
            />
            <Line
              dataKey="value"
              name={title}
              stroke={color}
              strokeWidth={2}
              dot={showDots ? { r: 2.5, fill: color, strokeWidth: 0 } : false}
              activeDot={{ r: 4 }}
              connectNulls={false}
              isAnimationActive={false}
            />
          </LineChart>
        </ResponsiveContainer>
      </div>
      <p className="text-muted-foreground text-center text-xs">{xLabel}</p>
      {note && <p className="text-muted-foreground mt-2 text-xs">{note}</p>}
    </figure>
  );
}
