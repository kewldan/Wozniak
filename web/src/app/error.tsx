"use client";

import Link from "next/link";
import { useEffect } from "react";
import { StatusPage } from "@/components/status-page";
import { Button } from "@/components/ui/button";
import { errorDigest, isOutdatedPage } from "@/lib/page-error";
import { useDocumentTitle } from "@/lib/use-url-state";

export default function PageError({
  error,
  retry,
}: {
  error: unknown;
  retry: () => void;
}) {
  useEffect(() => {
    console.error(error);
  }, [error]);
  useDocumentTitle("Ошибка панели");
  const outdated = isOutdatedPage(error);
  const digest = errorDigest(error);

  return (
    <StatusPage
      code={outdated ? undefined : "500"}
      title={outdated ? "Панель обновилась" : "Не удалось показать страницу"}
      role="alert"
      actions={
        <>
          <Button
            type="button"
            onClick={() => (outdated ? window.location.reload() : retry())}
          >
            {outdated ? "Обновить страницу" : "Повторить"}
          </Button>
          <Link
            href="/"
            className="touch-target text-link font-semibold hover:underline"
          >
            К списку задач
          </Link>
        </>
      }
    >
      <p>
        {outdated
          ? "Открытая вкладка осталась от прошлой версии. Обновите страницу, чтобы продолжить."
          : "В панели произошла ошибка. На задачи и их мониторинг она не влияет."}
      </p>
      {digest && (
        <p>
          Код для поиска в логах: <code>{digest}</code>
        </p>
      )}
    </StatusPage>
  );
}
