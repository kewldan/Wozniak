import type { Metadata } from "next";
import { JobsTable } from "@/components/jobs-overview";

export const metadata: Metadata = {
  title: "Таблица задач",
  description:
    "Сводная таблица задач, последних запусков и контрольных сроков.",
};

export default function TablePage() {
  return <JobsTable />;
}
