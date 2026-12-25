import type { Metadata } from "next";
import { Suspense } from "react";
import { JobsOverview } from "@/components/jobs-overview";
import { JournalSkeleton } from "@/components/loading-skeleton";

export const metadata: Metadata = {
  title: "Журнал задач | Wozniak",
  description:
    "Состояние задач по расписанию, последние запуски и мониторинг машин.",
};

export default function Home() {
  return (
    <Suspense fallback={<JournalSkeleton />}>
      <JobsOverview />
    </Suspense>
  );
}
