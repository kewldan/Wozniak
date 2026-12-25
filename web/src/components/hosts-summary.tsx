"use client";

import Link from "next/link";
import { useHosts } from "@/lib/api-hooks";
import { hostIssue, viewHosts } from "@/lib/host-view";

const named = 3;

/** One line above the jobs: the machine cards are far below a long list. */
export function HostsSummary() {
  const { data } = useHosts();
  const hosts = data?.items ?? [];
  const problems = viewHosts(hosts, { state: "problems", sort: "state" });
  const names = problems.slice(0, named).map((host) => host.name);
  const more = problems.length - names.length;
  return (
    <p
      className="hosts-summary"
      data-problem={problems.some(hostIssue) || undefined}
    >
      {hosts.length > 0 && (
        <Link href="/#machines" className="touch-target hover:underline">
          <span>
            {problems.length > 0
              ? `Машины не на связи: ${problems.length} из ${hosts.length} — ${names.join(", ")}${more > 0 ? ` и ещё ${more}` : ""}`
              : `Машины: ${hosts.length}, проблем нет`}
          </span>
        </Link>
      )}
    </p>
  );
}
