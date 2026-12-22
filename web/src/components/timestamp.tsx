import { useTimePreferences } from "@/components/display-settings";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { formatTimestamp } from "@/lib/format-monitoring";

export function Timestamp({
  value,
  now,
}: {
  value: string | null | undefined;
  now?: string;
}) {
  const preferences = useTimePreferences();
  if (!value) return "—";

  const { text, alternate } = formatTimestamp(value, now, preferences);
  return (
    <Tooltip>
      <TooltipTrigger
        render={<time className="whitespace-normal" dateTime={value} />}
      >
        {text}
      </TooltipTrigger>
      <TooltipContent>{alternate}</TooltipContent>
    </Tooltip>
  );
}
