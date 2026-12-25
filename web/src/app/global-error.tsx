"use client";

import { useEffect, useState } from "react";
import { errorDigest } from "@/lib/page-error";

// This page replaces the root layout, so it brings its own styles and theme.
const styles = `
  .fatal { color-scheme: light; --bg: #f9fafd; --fg: #0b1b33; --muted: #4a5a73; --link: #2143de; --on-link: #fafafa; }
  @media (prefers-color-scheme: dark) { .fatal:not([data-theme="light"]) { color-scheme: dark; --bg: #0d1322; --fg: #f5f7fb; --muted: #b7b7bd; --link: #93aaff; --on-link: #0d1322; } }
  .fatal[data-theme="dark"] { color-scheme: dark; --bg: #0d1322; --fg: #f5f7fb; --muted: #b7b7bd; --link: #93aaff; --on-link: #0d1322; }
  .fatal body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: var(--bg); color: var(--fg); font: 16px/1.5 "Manrope Variable", Arial, sans-serif; }
  .fatal main { box-sizing: border-box; width: 100%; max-width: 560px; padding: 32px 16px; }
  .fatal h1 { margin: 0 0 12px; font-size: 28px; line-height: 1.25; }
  .fatal p { margin: 0 0 12px; color: var(--muted); overflow-wrap: anywhere; }
  .fatal .actions { display: flex; flex-wrap: wrap; align-items: center; gap: 12px 24px; margin-top: 24px; }
  .fatal button { min-height: 44px; padding: 0 24px; border: 0; border-radius: 5px; background: var(--link); color: var(--on-link); font: inherit; font-weight: 650; cursor: pointer; }
  .fatal a { display: inline-flex; min-height: 44px; align-items: center; color: var(--link); font-weight: 600; }
  .fatal :focus-visible { outline: 2px solid var(--link); outline-offset: 2px; }
`;

export default function GlobalError({
  error,
  retry,
}: {
  error: unknown;
  retry: () => void;
}) {
  const [theme, setTheme] = useState<string>();
  useEffect(() => {
    console.error(error);
    try {
      setTheme(localStorage.getItem("wozniak-theme") ?? undefined);
    } catch {
      setTheme(undefined);
    }
  }, [error]);
  const digest = errorDigest(error);

  return (
    <html lang="ru" className="fatal" data-theme={theme}>
      <body>
        <title>Ошибка панели | Wozniak</title>
        <style>{styles}</style>
        <main role="alert">
          <h1>Панель не открылась</h1>
          <p>
            Произошла ошибка. На задачи и их мониторинг она не влияет. Повторите
            попытку, а если не поможет — сообщите администратору стенда.
          </p>
          {digest && (
            <p>
              Код для поиска в логах: <code>{digest}</code>
            </p>
          )}
          <div className="actions">
            <button type="button" onClick={() => retry()}>
              Повторить
            </button>
            <a href="/">К списку задач</a>
          </div>
        </main>
      </body>
    </html>
  );
}
