import type { Metadata } from "next";
import { Suspense } from "react";
import { JobsTable } from "@/components/job-table";
import { TableSkeleton } from "@/components/loading-skeleton";

export const metadata: Metadata = {
  title: "Таблица задач",
  description:
    "Сводная таблица задач, последних запусков и контрольных сроков.",
};

export default function TablePage() {
  return (
    <Suspense fallback={<TableSkeleton />}>
      <JobsTable />
    </Suspense>
  );
}
