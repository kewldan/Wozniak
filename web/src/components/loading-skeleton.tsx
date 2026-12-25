import { cn } from "@/lib/utils";

export function Skeleton({ className }: { className?: string }) {
  return (
    <span
      aria-hidden="true"
      className={cn("skeleton block rounded-md", className)}
    />
  );
}

export function RowsSkeleton({ label }: { label: string }) {
  return (
    <div role="status" aria-label={label} className="space-y-2">
      <Skeleton className="h-8 w-full" />
      {[0, 1, 2, 3].map((row) => (
        <Skeleton key={row} className="h-16 w-full" />
      ))}
    </div>
  );
}

export function InspectorSkeleton() {
  return (
    <aside
      role="status"
      aria-label="Загрузка выбранной задачи"
      className="space-y-3"
    >
      <Skeleton className="h-7 w-4/5" />
      <Skeleton className="h-4 w-32" />
      <Skeleton className="h-16 w-full" />
    </aside>
  );
}

export function JournalSkeleton() {
  return (
    <div className="journal">
      <div className="journal-main">
        <div className="table-heading">
          <h1>Задачи</h1>
        </div>
        <RowsSkeleton label="Загрузка списка задач" />
      </div>
      <InspectorSkeleton />
    </div>
  );
}

export function TableSkeleton() {
  return (
    <div className="registry">
      <div className="table-heading">
        <h1>Все задачи</h1>
      </div>
      <RowsSkeleton label="Загрузка списка задач" />
    </div>
  );
}

/** As tall as two charts with their captions, so that nothing jumps. */
export function ChartSkeleton({ label }: { label: string }) {
  return (
    <div role="status" aria-label={label} className="grid md:grid-cols-2">
      <Skeleton className="h-78 w-full" />
      <Skeleton className="h-78 w-full" />
    </div>
  );
}

export function DetailSkeleton({
  kind,
  showBack = true,
}: {
  kind: "job" | "run";
  showBack?: boolean;
}) {
  return (
    <div
      role="status"
      aria-label={
        kind === "run" ? "Загрузка деталей запуска" : "Загрузка задачи"
      }
      className={cn("space-y-5", showBack && "run-page")}
    >
      {showBack && <Skeleton className="h-6 w-36" />}
      <div className="detail-heading">
        <div className="w-full space-y-2">
          <Skeleton className="h-10 w-80 max-w-full" />
          <Skeleton className="h-5 w-40 max-w-full" />
        </div>
        <Skeleton className="h-6 w-24 shrink-0" />
      </div>
      <Skeleton className="h-78 w-full" />
      <Skeleton className="h-40 w-full" />
    </div>
  );
}
