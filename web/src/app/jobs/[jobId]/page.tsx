import type { Metadata } from "next";
import { Suspense } from "react";
import { DetailSkeleton } from "@/components/loading-skeleton";
import { JobDetails } from "./job-details";

export async function generateMetadata({
  params,
}: PageProps<"/jobs/[jobId]">): Promise<Metadata> {
  const { jobId } = await params;
  return {
    title: `Задача ${jobId}`,
    description: `Расписание, параметры и история запусков задачи ${jobId}.`,
  };
}

export default function JobPage({ params }: PageProps<"/jobs/[jobId]">) {
  return (
    <Suspense fallback={<DetailSkeleton kind="job" />}>
      <JobPageContent params={params} />
    </Suspense>
  );
}

async function JobPageContent({
  params,
}: Pick<PageProps<"/jobs/[jobId]">, "params">) {
  const { jobId } = await params;
  return <JobDetails key={jobId} jobId={jobId} />;
}
