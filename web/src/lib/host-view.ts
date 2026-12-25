import type { components } from "./api-types";

export type Host = components["schemas"]["Host"];
export type HostState = components["schemas"]["HostState"];

export const hostStates: Record<HostState, string> = {
  unreachable: "Машина недоступна",
  agent_down: "Агент не отвечает",
  unknown: "Нет данных",
  online: "На связи",
};

const order = Object.keys(hostStates);

export function hostStateLabel(state: string) {
  return Object.hasOwn(hostStates, state)
    ? hostStates[state as HostState]
    : "Неизвестно";
}

export const hostIssue = (host: Host) =>
  host.state === "unreachable" || host.state === "agent_down";

export type HostView = {
  state: HostState | "problems" | null;
  sort: "state" | "name";
};

export function viewHosts(hosts: Host[], { state, sort }: HostView) {
  // A state from a newer server goes after the known problems.
  const rank = (host: Host) => {
    const index = order.indexOf(host.state);
    return index < 0 ? 1.5 : index;
  };
  return hosts
    .filter((host) =>
      state === "problems" ? hostIssue(host) : !state || host.state === state,
    )
    .sort(
      (a, b) =>
        (sort === "state" ? rank(a) - rank(b) : 0) ||
        a.name.localeCompare(b.name, "ru", { numeric: true }),
    );
}
