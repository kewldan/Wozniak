"use client";

import { Moon, PanelLeft, Sun, Table2 } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTheme } from "next-themes";
import { useEffect, useState } from "react";
import { apiMode } from "@/lib/api-client";
import { useJobs } from "@/lib/api-hooks";
import { formatUtcClock } from "@/lib/format-monitoring";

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
        Обзор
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

export function UtcClock() {
  const [time, setTime] = useState("");
  const offset = useServerClockOffset();

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>;

    function tick() {
      const now = Date.now() + offset;
      setTime(formatUtcClock(new Date(now)));
      timer = setTimeout(tick, 60_000 - (now % 60_000));
    }

    tick();
    return () => clearTimeout(timer);
  }, [offset]);

  return (
    <time
      className="toolbar-clock"
      title="Текущее время в UTC"
      dateTime={time || undefined}
    >
      {time || "--:--"} UTC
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
      Демо-данные
    </span>
  );
}

export function ThemeToggle() {
  const mounted = useMounted();
  const { resolvedTheme, setTheme } = useTheme();
  const dark = mounted && resolvedTheme === "dark";

  return (
    <button
      type="button"
      aria-label="Тёмная тема"
      aria-pressed={dark}
      title={dark ? "Включить светлую тему" : "Включить тёмную тему"}
      disabled={!mounted}
      className="text-muted-foreground hover:bg-muted hover:text-foreground inline-grid size-9 shrink-0 cursor-pointer place-items-center rounded-lg max-md:size-11"
      onClick={() => setTheme(dark ? "light" : "dark")}
    >
      <Moon aria-hidden="true" className="size-4 dark:hidden" />
      <Sun aria-hidden="true" className="hidden size-4 dark:block" />
    </button>
  );
}

function useMounted() {
  const [mounted, setMounted] = useState(false);
  useEffect(() => setMounted(true), []);
  return mounted;
}
