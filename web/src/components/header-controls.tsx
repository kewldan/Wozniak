"use client";

import { PanelLeft, Table2 } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { useTimePreferences } from "@/components/display-settings";
import { apiMode } from "@/lib/api-client";
import { useJobs } from "@/lib/api-hooks";
import { formatClock, formatZone } from "@/lib/format-monitoring";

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
      : pathname?.startsWith("/jobs/")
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

export function DashboardClock() {
  const { timeZone } = useTimePreferences();
  const [now, setNow] = useState<Date>();
  const offset = useServerClockOffset();

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>;

    function tick() {
      const now = Date.now() + offset;
      setNow(new Date(now));
      timer = setTimeout(tick, 60_000 - (now % 60_000));
    }

    tick();
    return () => clearTimeout(timer);
  }, [offset]);

  const time = now && formatClock(now, timeZone);

  return (
    <time
      className="toolbar-clock"
      title={`Текущее время · ${timeZone}`}
      dateTime={time || undefined}
    >
      {time ?? "--:--"} {now && formatZone(now, timeZone)}
    </time>
  );
}

function useServerClockOffset() {
  const serverTime = useJobs().data?.server_time;
  const [offset, setOffset] = useState(0);

  useEffect(() => {
    if (serverTime && apiMode === "real") {
      setOffset(Date.parse(serverTime) - Date.now());
    }
  }, [serverTime]);

  return offset;
}

export function MockDataBadge() {
  if (apiMode !== "mock") {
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
