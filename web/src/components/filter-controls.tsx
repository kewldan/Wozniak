"use client";

import { Select } from "@base-ui/react/select";
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  Check,
  ChevronsUpDown,
  Filter,
  Search,
  X,
} from "lucide-react";
import { type ReactNode, useRef } from "react";
import type { Patch } from "@/lib/url-state";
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

export function ColumnFilter<Value extends string>({
  column,
  value,
  options,
  onChange,
}: {
  column: string;
  value: Value;
  options: Option<Value>[];
  onChange: (value: Value) => void;
}) {
  const box = useRef<HTMLSpanElement>(null);
  const active = options[0]?.value !== value;
  const current = options.find((option) => option.value === value);
  return (
    <span ref={box} className="column-filter">
      <Select.Root
        items={options}
        value={value}
        onValueChange={(next) => {
          if (next !== null) onChange(next);
        }}
        modal={false}
      >
        <Select.Trigger
          className="column-filter-trigger"
          data-active={active || undefined}
          aria-label={
            active && current
              ? `${column}: ${current.label}. Изменить фильтр`
              : `Фильтр по столбцу «${column}»`
          }
          title={`Фильтр по столбцу «${column}»`}
        >
          <Filter aria-hidden="true" />
        </Select.Trigger>
        <Select.Portal>
          <Select.Positioner
            anchor={box}
            alignItemWithTrigger={false}
            sideOffset={4}
            className="z-50"
          >
            <Select.Popup className="bg-popover text-popover-foreground border-border max-h-(--available-height) min-w-44 overflow-y-auto rounded-lg border p-1 shadow-lg">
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
    </span>
  );
}

export function ColumnHeader({
  label,
  active,
  desc,
  onSort,
  filters,
}: {
  label: string;
  active: boolean;
  desc: boolean;
  onSort?: () => void;
  filters?: ReactNode;
}) {
  const direction = active
    ? desc
      ? "Сортировать по возрастанию"
      : "Сортировать по убыванию"
    : "Сортировать";
  return (
    <div className="column-header">
      {onSort ? (
        <button
          type="button"
          className="column-sort"
          data-active={active || undefined}
          aria-label={`${label}. ${direction}`}
          title={direction}
          onClick={onSort}
        >
          <span>{label}</span>
          {active ? (
            desc ? (
              <ArrowDown aria-hidden="true" />
            ) : (
              <ArrowUp aria-hidden="true" />
            )
          ) : (
            <ArrowUpDown aria-hidden="true" className="column-sort-idle" />
          )}
        </button>
      ) : (
        <span className="column-title">{label}</span>
      )}
      {filters}
    </div>
  );
}

export function ResetButton({
  onClick,
  hidden = false,
}: {
  onClick: () => void;
  hidden?: boolean;
}) {
  return (
    <button
      type="button"
      className="filter-reset"
      onClick={onClick}
      style={hidden ? { visibility: "hidden" } : undefined}
      aria-hidden={hidden || undefined}
      tabIndex={hidden ? -1 : undefined}
    >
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
