"use client";

import { Clock3, Moon, Sun } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTheme } from "next-themes";
import { useEffect, useState } from "react";
import { apiMode } from "@/lib/api-client";
import { useJobs } from "@/lib/api-hooks";
import { formatUtcClock } from "@/lib/format-monitoring";

export function TasksNavLink() {
  return useMounted() ? <CurrentTasksLink /> : <TasksLink />;
}

function CurrentTasksLink() {
  const pathname = usePathname();
  return <TasksLink current={pathname === "/"} />;
}

function TasksLink({ current = false }: { current?: boolean }) {
  return (
    <Link
      href="/"
      aria-current={current ? "page" : undefined}
      className="text-muted-foreground hover:bg-muted hover:text-foreground inline-flex h-9 items-center rounded-lg px-2.5 text-sm font-semibold aria-[current=page]:bg-blue-100/80 aria-[current=page]:text-blue-950 sm:px-3 dark:aria-[current=page]:bg-blue-400/15 dark:aria-[current=page]:text-blue-200"
    >
      Задачи
    </Link>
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
    <div
      title="Текущее время в UTC"
      className="inline-flex h-9 items-center gap-1.5 rounded-lg border px-2.5 text-sm font-medium whitespace-nowrap tabular-nums sm:gap-2"
    >
      <Clock3 aria-hidden="true" className="text-muted-foreground size-4" />
      <time dateTime={time || undefined}>{time || "--:--"} UTC</time>
    </div>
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
      className="inline-flex h-9 items-center rounded-lg bg-amber-100/75 px-2.5 text-sm font-medium text-amber-900 dark:bg-amber-400/15 dark:text-amber-200"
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
      className="text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-ring inline-grid size-9 shrink-0 cursor-pointer place-items-center rounded-lg border focus-visible:outline-2 focus-visible:outline-offset-2"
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
