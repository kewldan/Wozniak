"use client";

import { Line, LineChart, ResponsiveContainer, Tooltip, XAxis } from "recharts";
import { useHostMetrics } from "@/lib/api-hooks";
import type { components } from "@/lib/api-types";
import { formatCompactTime, formatTime } from "@/lib/format-monitoring";

type Metrics = components["schemas"]["HostMetrics"];
type Metric = components["schemas"]["HostMetricPoint"]["metric"];
const gib = 1024 ** 3;
const hour = 60 * 60 * 1000;
const number = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 2 });

function format(value: number | undefined, unit = "") {
  return value === undefined ? "—" : number.format(value) + unit;
}

export function HostMetrics({ name }: { name: string }) {
  const { data, error } = useHostMetrics(name);
  if (!data?.latest.length) {
    return (
      <p className="text-muted-foreground text-xs">
        {error
          ? "Не удалось получить метрики."
          : data
            ? "Замеров пока нет."
            : "Загрузка метрик…"}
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
    <div className="space-y-2 border-t pt-3">
      <p className="text-muted-foreground text-xs">
        {error || data.stale ? "Устаревшие метрики" : "Актуальные замеры"} ·{" "}
        <time dateTime={latest}>{formatTime(latest)} UTC</time>
      </p>
      {uptime !== undefined && (
        <p className="text-sm">Аптайм {format(uptime / 3600, " ч")}</p>
      )}
      {current("load1") !== undefined && (
        <Series
          data={data}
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
  title,
  chartLabel = title,
  metric,
  mount = null,
  bytes = false,
  children,
}: {
  data: Metrics;
  title: string;
  chartLabel?: string;
  metric: Metric;
  mount?: string | null;
  bytes?: boolean;
  children: string;
}) {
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
        <div className="h-14 min-w-0">
          <ResponsiveContainer width="100%" height="100%">
            <LineChart
              data={points}
              title={`${chartLabel} · последние 24 часа`}
              margin={{ top: 5, right: 4, bottom: 3, left: 4 }}
            >
              <XAxis dataKey="at" hide />
              <Tooltip
                labelFormatter={(at) =>
                  `${formatCompactTime(new Date(Number(at)).toISOString(), data.to)} UTC`
                }
                formatter={(value) =>
                  typeof value === "number"
                    ? format(value, bytes ? " ГиБ" : "")
                    : "—"
                }
                contentStyle={{
                  backgroundColor: "var(--popover)",
                  borderColor: "var(--border)",
                  color: "var(--popover-foreground)",
                }}
                itemStyle={{ color: "var(--popover-foreground)" }}
                isAnimationActive={false}
              />
              <Line
                dataKey="value"
                name={chartLabel}
                stroke="var(--primary)"
                strokeWidth={2}
                dot={{ r: 1.5, fill: "var(--primary)", strokeWidth: 0 }}
                connectNulls={false}
                isAnimationActive={false}
              />
            </LineChart>
          </ResponsiveContainer>
        </div>
      )}
    </figure>
  );
}
