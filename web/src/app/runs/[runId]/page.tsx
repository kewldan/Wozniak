import type { Metadata } from "next";
import { Suspense } from "react";
import { DetailSkeleton } from "@/components/loading-skeleton";
import { RunDetails } from "./run-details";

export async function generateMetadata({
  params,
}: PageProps<"/runs/[runId]">): Promise<Metadata> {
  const { runId } = await params;
  return {
    title: `Запуск ${runId}`,
    description: `Статус, протокол и метрики запуска ${runId}.`,
  };
}

export default function RunPage({ params }: PageProps<"/runs/[runId]">) {
  return (
    <Suspense fallback={<DetailSkeleton kind="run" />}>
      <RunPageContent params={params} />
    </Suspense>
  );
}

async function RunPageContent({
  params,
}: Pick<PageProps<"/runs/[runId]">, "params">) {
  const { runId } = await params;
  return <RunDetails key={runId} runId={runId} />;
}
