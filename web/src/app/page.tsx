import type { Metadata } from "next";
import { JobsOverview } from "@/components/jobs-overview";

export const metadata: Metadata = {
  title: "Журнал задач | Wozniak",
  description:
    "Состояние задач по расписанию, последние запуски и мониторинг машин.",
};

export default function Home() {
  return <JobsOverview />;
}
