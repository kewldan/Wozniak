import type { Metadata } from "next";
import Link from "next/link";
import { StatusPage } from "@/components/status-page";

export const metadata: Metadata = { title: "Страница не найдена" };

export default function NotFound() {
  return (
    <StatusPage
      code="404"
      title="Страница не найдена"
      actions={
        <>
          <Link href="/" className="open-run">
            К списку задач
          </Link>
          <Link
            href="/table"
            className="touch-target text-link font-semibold hover:underline"
          >
            Открыть таблицу
          </Link>
        </>
      }
    >
      <p>
        По этому адресу в панели ничего нет. Проверьте ссылку или начните со
        списка задач.
      </p>
    </StatusPage>
  );
}
