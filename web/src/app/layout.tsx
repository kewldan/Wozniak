import type { Metadata } from "next";
import "./globals.css";
import { Geist } from "next/font/google";
import Link from "next/link";
import { ThemeProvider } from "next-themes";
import {
  MockDataBadge,
  TasksNavLink,
  ThemeToggle,
  UtcClock,
} from "@/components/header-controls";
import { Logo } from "@/components/logo";
import { cn } from "@/lib/utils";

const geist = Geist({ subsets: ["latin"], variable: "--font-sans" });

export const metadata: Metadata = {
  title: "Wozniak",
  description: "Мониторинг запусков задач по расписанию",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html
      lang="ru"
      className={cn("font-sans", geist.variable)}
      suppressHydrationWarning
    >
      <body className="min-h-screen">
        <ThemeProvider attribute="class" storageKey="wozniak-theme">
          <header className="bg-card border-b">
            <div className="mx-auto flex min-h-16 max-w-360 flex-wrap items-center justify-between gap-x-3 gap-y-2 px-4 py-2 sm:px-8">
              <div className="flex items-center gap-3 sm:gap-5">
                <Link
                  href="/"
                  className="flex items-center gap-2.5 text-base font-semibold tracking-tight sm:text-lg"
                >
                  <Logo className="size-9 shrink-0" />
                  Wozniak
                </Link>
                <nav
                  aria-label="Основная навигация"
                  className="border-l pl-3 sm:pl-5"
                >
                  <TasksNavLink />
                </nav>
              </div>
              <div className="flex items-center gap-2">
                <MockDataBadge />
                <UtcClock />
                <ThemeToggle />
              </div>
            </div>
          </header>
          <main className="mx-auto max-w-360 px-4 py-7 sm:px-8 sm:py-10">
            {children}
          </main>
        </ThemeProvider>
      </body>
    </html>
  );
}
