import type { Metadata } from "next";
import "@fontsource-variable/manrope";
import "@fontsource/ibm-plex-mono/400.css";
import "./globals.css";
import Link from "next/link";
import { ThemeProvider } from "next-themes";
import {
  DisplaySettingsProvider,
  SettingsPopover,
} from "@/components/display-settings";
import {
  DashboardClock,
  MockDataBadge,
  TasksNavLink,
} from "@/components/header-controls";
import { Logo } from "@/components/logo";
import { TooltipProvider } from "@/components/ui/tooltip";

export const metadata: Metadata = {
  title: { default: "Wozniak", template: "%s | Wozniak" },
  description: "Мониторинг запусков задач по расписанию",
  openGraph: {
    siteName: "Wozniak",
    locale: "ru_RU",
    type: "website",
  },
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="ru" className="no-scrollbar" suppressHydrationWarning>
      <body className="min-h-screen">
        <ThemeProvider attribute="class" storageKey="wozniak-theme">
          <DisplaySettingsProvider>
            <TooltipProvider delay={300}>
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
                  <DashboardClock />
                  <SettingsPopover />
                </div>
              </header>
              <main id="main-content">{children}</main>
            </TooltipProvider>
          </DisplaySettingsProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
