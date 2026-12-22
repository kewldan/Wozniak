import { cn } from "@/lib/utils";

export function Skeleton({ className }: { className?: string }) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        "bg-muted block rounded-md motion-safe:animate-pulse",
        className,
      )}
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

export function ChartSkeleton({ label }: { label: string }) {
  return (
    <div role="status" aria-label={label} className="grid gap-3 md:grid-cols-2">
      <Skeleton className="h-44 w-full" />
      <Skeleton className="h-44 w-full" />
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
      {showBack && <Skeleton className="h-5 w-36" />}
      <div className="detail-heading">
        <div className="w-full space-y-2">
          <Skeleton className="h-10 w-80 max-w-full" />
          <Skeleton className="h-5 w-40 max-w-full" />
        </div>
        <Skeleton className="h-6 w-24 shrink-0" />
      </div>
      <div className="detail-grid">
        <div className="space-y-3">
          <Skeleton className="h-6 w-44" />
          <Skeleton className="h-40 w-full" />
        </div>
        <div className="space-y-3">
          <Skeleton className="h-6 w-36" />
          <Skeleton className="h-40 w-full" />
        </div>
      </div>
    </div>
  );
}
