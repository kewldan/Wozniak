import type { Metadata } from "next";
import "@fontsource-variable/manrope";
import "@fontsource/ibm-plex-mono/400.css";
import "./globals.css";
import Link from "next/link";
import { ThemeProvider } from "next-themes";
import {
  MockDataBadge,
  TasksNavLink,
  ThemeToggle,
  UtcClock,
} from "@/components/header-controls";
import { Logo } from "@/components/logo";

export const metadata: Metadata = {
  title: "Wozniak",
  description: "Мониторинг запусков задач по расписанию",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="ru" suppressHydrationWarning>
      <body className="min-h-screen">
        <ThemeProvider attribute="class" storageKey="wozniak-theme">
          <a href="#main-content" className="skip-link">
            К основному содержимому
          </a>
          <header className="toolbar">
            <Link href="/" className="brand">
              <Logo className="size-7 shrink-0" />
              Wozniak
            </Link>
            <TasksNavLink />
            <div className="toolbar-controls">
              <MockDataBadge />
              <UtcClock />
              <ThemeToggle />
            </div>
          </header>
          <main id="main-content">{children}</main>
        </ThemeProvider>
      </body>
    </html>
  );
}
