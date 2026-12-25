"use client";

import { PanelLeft, Table2 } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { useTimePreferences } from "@/components/display-settings";
import { formatClock, formatZone } from "@/lib/format-monitoring";
import { useServerNow } from "@/lib/server-clock";

export function TasksNavLink() {
  return useMounted() ? <CurrentTasksLinks /> : <TasksLinks />;
}

function CurrentTasksLinks() {
  return <TasksLinks pathname={usePathname()} />;
}

function TasksLinks({ pathname }: { pathname?: string }) {
  const overview =
    pathname === "/"
      ? "page"
      : pathname?.startsWith("/jobs/") || pathname?.startsWith("/runs/")
        ? "location"
        : undefined;
  return (
    <nav className="views" aria-label="Основная навигация">
      <Link href="/" aria-current={overview}>
        <PanelLeft aria-hidden="true" />
        Журнал
      </Link>
      <Link
        href="/table"
        aria-current={pathname === "/table" ? "page" : undefined}
      >
        <Table2 aria-hidden="true" />
        Таблица
      </Link>
    </nav>
  );
}

/** Lists show times without a zone, so this is where the page names it. */
export function DashboardClock() {
  const { timeZone } = useTimePreferences();
  const current = useServerNow();
  const now = current ? new Date(current) : null;
  const time = now && formatClock(now, timeZone);

  return (
    <time
      className="toolbar-clock"
      title="Время сервера. Все времена на странице — в этом часовом поясе"
      dateTime={time || undefined}
    >
      {time ?? "--:--"} {now && formatZone(now, timeZone)}
    </time>
  );
}

export function MockDataBadge() {
  if (process.env.NEXT_PUBLIC_API_MODE !== "mock") {
    return null;
  }

  return (
    <span
      title="Панель собрана с NEXT_PUBLIC_API_MODE=mock и показывает тестовые данные"
      className="demo-label"
    >
      Демо
    </span>
  );
}

function useMounted() {
  const [mounted, setMounted] = useState(false);
  useEffect(() => setMounted(true), []);
  return mounted;
}
