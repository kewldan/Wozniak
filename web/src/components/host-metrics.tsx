"use client";

import { Line, LineChart, XAxis } from "recharts";
import { useTimePreferences } from "@/components/display-settings";
import { Skeleton } from "@/components/loading-skeleton";
import { Timestamp } from "@/components/timestamp";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
} from "@/components/ui/chart";
import { useHostMetrics } from "@/lib/api-hooks";
import type { components } from "@/lib/api-types";
import { formatTimestamp } from "@/lib/format-monitoring";
import { useInitialAnimation } from "@/lib/use-motion";

type Metrics = components["schemas"]["HostMetrics"];
type Metric = components["schemas"]["HostMetricPoint"]["metric"];
const gib = 1024 ** 3;
const hour = 60 * 60 * 1000;
const number = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 2 });

function format(value: number | undefined, unit = "") {
  return value === undefined ? "—" : number.format(value) + unit;
}

export function HostMetrics({ name, now }: { name: string; now: string }) {
  const { data, error } = useHostMetrics(name);
  if (!data && !error) {
    return (
      <div
        role="status"
        aria-label="Загрузка метрик машины"
        className="space-y-2 border-t pt-3"
      >
        <Skeleton className="h-4 w-36" />
        <Skeleton className="h-14 w-full" />
      </div>
    );
  }
  if (!data?.latest.length) {
    return (
      <p className="text-muted-foreground text-xs">
        {error ? "Не удалось получить метрики." : "Замеров пока нет."}
      </p>
    );
  }
  const current = (metric: Metric, mount: string | null = null) =>
    data.latest.find(
      (point) => point.metric === metric && point.mount === mount,
    )?.value;
  const capacity = (
    available: number | undefined,
    total: number | undefined,
  ) => {
    const display = (value: number | undefined) =>
      format(value === undefined ? undefined : value / gib, " ГиБ");
    return total === undefined
      ? display(available)
      : `${display(available)} из ${display(total)}`;
  };
  const mounts = [
    ...new Set(data.latest.flatMap((point) => point.mount ?? [])),
  ];
  const uptime = current("uptime_seconds");
  const latest = data.latest[0].at;
  return (
    <div className="motion-enter space-y-2 border-t pt-3">
      <p className="text-muted-foreground text-xs">
        {error || data.stale ? "Устаревшие метрики" : "Актуальные замеры"} ·{" "}
        <Timestamp value={latest} now={now} />
      </p>
      {uptime !== undefined && (
        <p className="text-sm">Аптайм {format(uptime / 3600, " ч")}</p>
      )}
      {current("load1") !== undefined && (
        <Series
          data={data}
          now={now}
          title="Нагрузка (1 / 5 / 15 мин)"
          chartLabel="Нагрузка за 1 мин"
          metric="load1"
        >
          {(["load1", "load5", "load15"] as const)
            .map((metric) => format(current(metric)))
            .join(" / ")}
        </Series>
      )}
      {current("memory_available_bytes") !== undefined && (
        <Series
          data={data}
          now={now}
          title="Свободно памяти"
          metric="memory_available_bytes"
          bytes
        >
          {capacity(
            current("memory_available_bytes"),
            current("memory_total_bytes"),
          )}
        </Series>
      )}
      {mounts.map((mount) => (
        <Series
          key={mount}
          data={data}
          now={now}
          title={`Свободно на ${mount}`}
          metric="disk_available_bytes"
          mount={mount}
          bytes
        >
          {capacity(
            current("disk_available_bytes", mount),
            current("disk_total_bytes", mount),
          )}
        </Series>
      ))}
    </div>
  );
}

function Series({
  data,
  now,
  title,
  chartLabel = title,
  metric,
  mount = null,
  bytes = false,
  children,
}: {
  data: Metrics;
  now: string;
  title: string;
  chartLabel?: string;
  metric: Metric;
  mount?: string | null;
  bytes?: boolean;
  children: string;
}) {
  const preferences = useTimePreferences();
  const animate = useInitialAnimation(600);
  const values = new Map(
    data.items
      .filter((point) => point.metric === metric && point.mount === mount)
      .map((point) => [Date.parse(point.at), point.value / (bytes ? gib : 1)]),
  );
  const points = [];
  if (values.size > 0) {
    for (let at = Date.parse(data.from); at < Date.parse(data.to); at += hour) {
      points.push({ at, value: values.get(at) ?? null });
    }
  }

  return (
    <figure className="min-w-0">
      <figcaption className="flex flex-wrap justify-between gap-x-2 text-sm">
        <span className="text-muted-foreground break-all">{title}</span>
        <span className="tabular-nums">{children}</span>
      </figcaption>
      {points.length > 0 && (
        <ChartContainer
          config={{ value: { label: chartLabel, color: "var(--primary)" } }}
          className="aspect-auto h-14 w-full"
        >
          <LineChart
            data={points}
            title={`${chartLabel} · последние 24 часа`}
            margin={{ top: 5, right: 4, bottom: 3, left: 4 }}
          >
            <XAxis dataKey="at" hide />
            <ChartTooltip
              isAnimationActive={false}
              content={
                <ChartTooltipContent
                  labelFormatter={(_label, payload) => {
                    const point = payload?.[0]?.payload as
                      | { at: number }
                      | undefined;
                    if (!point) return "";
                    const value = new Date(point.at).toISOString();
                    const { text, alternate } = formatTimestamp(
                      value,
                      now,
                      preferences,
                    );
                    return `${text} · ${alternate}`;
                  }}
                  formatter={(value, name) => (
                    <>
                      <div
                        className="h-2.5 w-2.5 shrink-0 rounded-[2px]"
                        style={{ backgroundColor: "var(--primary)" }}
                      />
                      <div className="flex flex-1 items-center justify-between leading-none">
                        <span className="text-muted-foreground">
                          {String(name)}
                        </span>
                        <span className="text-foreground font-mono font-medium tabular-nums">
                          {typeof value === "number"
                            ? format(value, bytes ? " ГиБ" : "")
                            : "—"}
                        </span>
                      </div>
                    </>
                  )}
                />
              }
            />
            <Line
              dataKey="value"
              name={chartLabel}
              stroke="var(--primary)"
              strokeWidth={2}
              dot={{ r: 1.5, fill: "var(--primary)", strokeWidth: 0 }}
              connectNulls={false}
              isAnimationActive={animate}
              animationDuration={450}
              animationEasing="ease-out"
            />
          </LineChart>
        </ChartContainer>
      )}
    </figure>
  );
}
