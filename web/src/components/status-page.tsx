import type { ReactNode } from "react";

/** Message that takes the place of a page or of a block without data. */
export function StatusPage({
  code,
  title,
  children,
  actions,
  heading: Heading = "h1",
  role,
}: {
  code?: string;
  title: string;
  children: ReactNode;
  actions?: ReactNode;
  heading?: "h1" | "h2";
  role?: "alert";
}) {
  return (
    <section className="status-page" role={role}>
      {code && <p className="status-code">{code}</p>}
      <Heading>{title}</Heading>
      <div className="status-text">{children}</div>
      {actions && <div className="status-actions">{actions}</div>}
    </section>
  );
}
