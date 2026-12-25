import { deadline, deadlinePassed, type Job } from "@/lib/job-view";
import { useServerNow } from "@/lib/server-clock";
import { Timestamp } from "./timestamp";

/** The words tell a passed deadline from a future one, the colour only helps. */
export function DeadlineCell({ job }: { job: Job }) {
  const { at, label } = deadline(job);
  const passed = deadlinePassed(job, useServerNow());
  return (
    <span className="deadline" data-passed={passed || undefined}>
      <Timestamp value={at} future />
      <span className="deadline-label">
        {label === "старт"
          ? passed
            ? "старт просрочен"
            : "старт"
          : passed
            ? "завершение просрочено"
            : "завершение"}
      </span>
    </span>
  );
}
