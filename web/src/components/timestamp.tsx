import { useTimePreferences } from "@/components/display-settings";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { formatListTime, formatTimestamp } from "@/lib/format-monitoring";
import { deadline, deadlinePassed, type Job } from "@/lib/job-view";
import { useServerNow } from "@/lib/server-clock";

/**
 * `list` follows the display settings, `age` is for freshness, where only the
 * distance matters, and `full` shows seconds and zone for matching with logs.
 */
export function Timestamp({
  value,
  variant = "list",
  future = false,
}: {
  value: string | null | undefined;
  variant?: "list" | "age" | "full";
  /** Deadlines may lie ahead; events never do. */
  future?: boolean;
}) {
  const { mode, timeZone } = useTimePreferences();
  const now = useServerNow() || Date.now();
  if (!value) return "—";

  const { full, relative } = formatTimestamp(value, now, timeZone, {
    past: !future,
  });
  if (variant === "full") {
    return (
      <time dateTime={value}>
        <span className="whitespace-nowrap">{full}</span>{" "}
        <span className="text-muted-foreground font-normal whitespace-nowrap">
          ({relative})
        </span>
      </time>
    );
  }
  const recent = Math.abs(Date.parse(value) - now) < 86_400_000;
  const text =
    recent && (variant === "age" || mode === "relative")
      ? relative
      : formatListTime(value, now, timeZone);
  return (
    <Tooltip>
      <TooltipTrigger
        render={<time className="whitespace-nowrap" dateTime={value} />}
      >
        {text}
      </TooltipTrigger>
      <TooltipContent>
        {full} · {relative}
      </TooltipContent>
    </Tooltip>
  );
}

/** One line about the current deadline, readable both before and after it. */
export function JobDeadline({ job }: { job: Job }) {
  const { mode } = useTimePreferences();
  const passed = deadlinePassed(job, useServerNow());
  const { at, label } = deadline(job);
  const start = label === "старт";
  const until = mode === "relative" ? "" : "до ";
  return (
    <>
      {passed
        ? start
          ? "Старт ожидался "
          : "Завершение ожидалось "
        : start
          ? "Следующий старт "
          : "Завершение ожидается "}
      {until}
      <Timestamp value={at} future />
      {passed && ", срок прошёл"}
    </>
  );
}
