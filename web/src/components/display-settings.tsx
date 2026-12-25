"use client";

import { Popover } from "@base-ui/react/popover";
import { Settings } from "lucide-react";
import { useTheme } from "next-themes";
import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useId,
  useState,
} from "react";
import {
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@/components/ui/combobox";
import {
  isTimeZoneSupported,
  type TimePreferences,
} from "@/lib/format-monitoring";

const defaults: TimePreferences = { mode: "auto", timeZone: "UTC" };
const storageKey = "wozniak-time";
const TimePreferencesContext = createContext<{
  preferences: TimePreferences;
  setPreferences: (preferences: TimePreferences) => void;
}>({ preferences: defaults, setPreferences: () => {} });

export function DisplaySettingsProvider({ children }: { children: ReactNode }) {
  const [preferences, setPreferences] = useState(defaults);

  useEffect(() => {
    try {
      const stored = JSON.parse(localStorage.getItem(storageKey) ?? "null");
      if (
        typeof stored?.timeZone === "string" &&
        timeZones.some(({ value }) => value === stored.timeZone)
      ) {
        setPreferences({
          // "absolute" from earlier versions is now what "auto" does.
          mode: stored.mode === "relative" ? "relative" : "auto",
          timeZone: isTimeZoneSupported(stored.timeZone)
            ? stored.timeZone
            : defaults.timeZone,
        });
      }
    } catch {
      setPreferences(defaults);
    }
  }, []);

  function update(next: TimePreferences) {
    setPreferences(next);
    try {
      localStorage.setItem(storageKey, JSON.stringify(next));
    } catch {
      return;
    }
  }

  return (
    <TimePreferencesContext.Provider
      value={{ preferences, setPreferences: update }}
    >
      {children}
    </TimePreferencesContext.Provider>
  );
}

export function useTimePreferences() {
  return useContext(TimePreferencesContext).preferences;
}

export function SettingsPopover() {
  return (
    <Popover.Root>
      <Popover.Trigger
        aria-label="Настройки"
        className="hover:bg-foreground/10 group inline-grid size-9 shrink-0 place-items-center rounded-lg transition-colors motion-reduce:transition-none"
      >
        <Settings
          aria-hidden
          className="size-4 transition-transform duration-200 group-data-[popup-open]:rotate-90 motion-reduce:transition-none"
        />
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner align="end" sideOffset={8} className="z-50">
          <Popover.Popup
            initialFocus={false}
            className="border-border bg-popover text-popover-foreground w-80 max-w-[calc(100vw-1rem)] origin-(--transform-origin) space-y-3 rounded-xl border p-4 text-sm shadow-lg transition-[opacity,transform] duration-150 ease-out data-[ending-style]:scale-95 data-[ending-style]:opacity-0 data-[starting-style]:scale-95 data-[starting-style]:opacity-0 motion-reduce:transition-none"
          >
            <Popover.Title className="font-semibold">Настройки</Popover.Title>
            <SettingsFields />
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  );
}

const timeZones = [
  ["-12:00", "Бейкер и Хауленд"],
  ["-11:00", "Паго-Паго"],
  ["-10:00", "Гонолулу"],
  ["-09:30", "Маркизские острова"],
  ["-09:00", "Острова Гамбье"],
  ["-08:00", "Питкэрн"],
  ["-07:00", "Финикс"],
  ["-06:00", "Гватемала"],
  ["-05:00", "Богота, Лима"],
  ["-04:00", "Каракас, Ла-Пас"],
  ["-03:30", "Ньюфаундленд зимой"],
  ["-03:00", "Буэнос-Айрес, Сан-Паулу"],
  ["-02:30", "Ньюфаундленд летом"],
  ["-02:00", "Фернанду-ди-Норонья"],
  ["-01:00", "Кабо-Верде"],
  ["UTC", "Всемирное время, Рейкьявик"],
  ["+01:00", "Алжир, Тунис"],
  ["+02:00", "Калининград, Йоханнесбург"],
  ["+03:00", "Москва, Минск, Стамбул"],
  ["+03:30", "Тегеран"],
  ["+04:00", "Самара, Дубай, Тбилиси"],
  ["+04:30", "Кабул"],
  ["+05:00", "Екатеринбург, Ташкент"],
  ["+05:30", "Дели, Коломбо"],
  ["+05:45", "Катманду"],
  ["+06:00", "Омск, Дакка"],
  ["+06:30", "Янгон"],
  ["+07:00", "Новосибирск, Бангкок"],
  ["+08:00", "Иркутск, Пекин, Сингапур"],
  ["+08:45", "Юкла"],
  ["+09:00", "Якутск, Токио, Сеул"],
  ["+09:30", "Дарвин"],
  ["+10:00", "Владивосток, Брисбен"],
  ["+10:30", "Остров Лорд-Хау зимой"],
  ["+11:00", "Магадан, Нумеа"],
  ["+12:00", "Камчатка, Фиджи"],
  ["+12:45", "Острова Чатем зимой"],
  ["+13:00", "Самоа, Тонга"],
  ["+13:45", "Острова Чатем летом"],
  ["+14:00", "Киритимати"],
].map(([value, name]) => ({
  value,
  label: value === "UTC" ? `UTC · ${name}` : `UTC${value} · ${name}`,
}));

function SettingsFields() {
  const { preferences, setPreferences } = useContext(TimePreferencesContext);
  const { theme, setTheme } = useTheme();
  const zoneId = useId();
  const [supported] = useState(() =>
    timeZones.filter(({ value }) => isTimeZoneSupported(value)),
  );
  const zone =
    timeZones.find(({ value }) => value === preferences.timeZone) ?? null;

  return (
    <>
      <PillChoice
        label="Время в списках"
        value={preferences.mode}
        options={[
          ["auto", "Точное"],
          ["relative", "Сколько прошло"],
        ]}
        onChange={(mode) => setPreferences({ ...preferences, mode })}
      />
      <div className="grid gap-1">
        <label htmlFor={zoneId}>Часовой пояс</label>
        <Combobox
          items={supported}
          value={zone}
          onValueChange={(item) => {
            if (item) setPreferences({ ...preferences, timeZone: item.value });
          }}
          autoHighlight
        >
          <ComboboxInput
            id={zoneId}
            placeholder="Город или смещение UTC"
            className="w-full"
            onFocus={(event) => event.currentTarget.select()}
          />
          <ComboboxContent align="start" sideOffset={4}>
            <ComboboxEmpty>Часовой пояс не найден</ComboboxEmpty>
            <ComboboxList>
              {(item: (typeof timeZones)[number]) => (
                <ComboboxItem key={item.value} value={item}>
                  {item.label}
                </ComboboxItem>
              )}
            </ComboboxList>
          </ComboboxContent>
        </Combobox>
      </div>
      <PillChoice
        label="Тема"
        value={theme ?? "system"}
        options={[
          ["light", "Светлая"],
          ["dark", "Тёмная"],
          ["system", "Как в ОС"],
        ]}
        onChange={setTheme}
      />
    </>
  );
}

function PillChoice<Value extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: Value;
  options: readonly (readonly [Value, string])[];
  onChange: (value: Value) => void;
}) {
  const name = useId();
  return (
    <fieldset className="min-w-0">
      <legend className="mb-1">{label}</legend>
      <div className="bg-muted grid auto-cols-fr grid-flow-col gap-1 rounded-full p-1">
        {options.map(([option, text]) => (
          <label key={option} className="relative cursor-pointer">
            <input
              type="radio"
              name={name}
              checked={option === value}
              onChange={() => onChange(option)}
              className="peer sr-only"
            />
            <span className="text-muted-foreground peer-checked:bg-background peer-checked:text-foreground peer-focus-visible:ring-ring block rounded-full px-2 py-1.5 text-center font-medium whitespace-nowrap transition-[background-color,color,box-shadow] duration-150 peer-checked:shadow-sm peer-focus-visible:ring-2 motion-reduce:transition-none">
              {text}
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}
