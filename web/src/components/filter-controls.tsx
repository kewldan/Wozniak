"use client";

import { Select } from "@base-ui/react/select";
import {
  ArrowDown,
  ArrowUp,
  Check,
  ChevronsUpDown,
  Search,
  X,
} from "lucide-react";
import { useRef } from "react";
import {
  hostNames,
  type Job,
  type JobFilters,
  type JobSort,
  jobStates,
  type SortKey,
  sortLabels,
  startsDescending,
  stateLabel,
} from "@/lib/job-view";
import { type Patch, resetJobView, sortPatch } from "@/lib/url-state";
import { useUrlText } from "@/lib/use-url-state";

type Option<Value extends string> = { value: Value; label: string };

export function FilterSelect<Value extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: Value;
  options: Option<Value>[];
  onChange: (value: Value) => void;
}) {
  const box = useRef<HTMLDivElement>(null);
  return (
    <div ref={box} className="filter-select">
      <Select.Root
        items={options}
        value={value}
        onValueChange={(next) => {
          if (next !== null) onChange(next);
        }}
        modal={false}
      >
        <Select.Label>{label}</Select.Label>
        <Select.Trigger>
          {/* Hidden labels keep the width of the longest option. */}
          <span className="filter-value">
            <Select.Value />
            {options.map((option) => (
              <span key={option.value} aria-hidden="true">
                {option.label}
              </span>
            ))}
          </span>
          <Select.Icon>
            <ChevronsUpDown aria-hidden className="size-4" />
          </Select.Icon>
        </Select.Trigger>
        <Select.Portal>
          <Select.Positioner
            anchor={box}
            alignItemWithTrigger={false}
            sideOffset={4}
            className="z-50"
          >
            <Select.Popup className="bg-popover text-popover-foreground border-border max-h-(--available-height) w-(--anchor-width) overflow-y-auto rounded-lg border p-1 shadow-lg">
              <Select.List>
                {options.map((option) => (
                  <Select.Item
                    key={option.value}
                    value={option.value}
                    className="data-highlighted:bg-muted grid cursor-pointer grid-cols-[1rem_1fr] items-center gap-2 rounded-md p-2 text-sm wrap-anywhere outline-none"
                  >
                    <span className="size-4">
                      <Select.ItemIndicator>
                        <Check aria-hidden className="size-4" />
                      </Select.ItemIndicator>
                    </span>
                    <Select.ItemText>{option.label}</Select.ItemText>
                  </Select.Item>
                ))}
              </Select.List>
            </Select.Popup>
          </Select.Positioner>
        </Select.Portal>
      </Select.Root>
    </div>
  );
}

export function ResetButton({ onClick }: { onClick: () => void }) {
  return (
    <button type="button" className="filter-reset" onClick={onClick}>
      <X aria-hidden className="size-4" />
      Сбросить
    </button>
  );
}

type Update = (patch: Patch) => void;

export function JobSearch({
  query,
  update,
}: {
  query: string;
  update: Update;
}) {
  const [draft, setDraft] = useUrlText(query, (q) => update({ q }));
  return (
    <label className="job-search">
      <Search aria-hidden="true" />
      <input
        type="search"
        aria-label="Поиск задач"
        placeholder="Имя, ID, машина, сообщение"
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
      />
    </label>
  );
}

/** Filters shared by the journal and the table. */
export function JobFilterBar({
  jobs,
  view,
  sorts,
  update,
  sortClassName,
}: {
  jobs: Job[];
  view: JobFilters & { sort: JobSort };
  sorts: readonly SortKey[];
  update: Update;
  sortClassName?: string;
}) {
  const hosts = hostNames(jobs);
  if (view.host && !hosts.includes(view.host)) hosts.unshift(view.host);
  const { key, desc } = view.sort;
  const Arrow = desc ? ArrowDown : ArrowUp;
  const direction = desc
    ? "По убыванию. Сортировать по возрастанию"
    : "По возрастанию. Сортировать по убыванию";
  const changed =
    view.query ||
    view.state ||
    view.host ||
    key !== "state" ||
    desc !== startsDescending(key);

  return (
    <div className="filter-bar">
      <FilterSelect
        label="Состояние"
        value={view.state ?? "all"}
        options={[
          { value: "all", label: "Любое" },
          { value: "problems", label: "Требуют внимания" },
          ...jobStates.map((state) => ({
            value: state,
            label: stateLabel(state),
          })),
        ]}
        onChange={(state) => update({ state: state === "all" ? null : state })}
      />
      {(hosts.length > 1 || view.host) && (
        <FilterSelect
          label="Машина"
          value={view.host ?? ""}
          options={[
            { value: "", label: "Любая" },
            ...hosts.map((host) => ({ value: host, label: host })),
          ]}
          onChange={(host) => update({ host })}
        />
      )}
      <div className={`filter-sort ${sortClassName ?? ""}`}>
        <FilterSelect
          label="Сортировка"
          value={key}
          options={sorts.map((value) => ({
            value,
            label: value === "state" ? "Сначала проблемы" : sortLabels[value],
          }))}
          onChange={(next) =>
            update(sortPatch({ key: next, desc: startsDescending(next) }))
          }
        />
        <button
          type="button"
          className="filter-direction"
          aria-label={direction}
          title={direction}
          onClick={() => update(sortPatch({ key, desc: !desc }))}
        >
          <Arrow aria-hidden="true" className="size-4" />
        </button>
      </div>
      {changed && <ResetButton onClick={() => update(resetJobView)} />}
    </div>
  );
}
