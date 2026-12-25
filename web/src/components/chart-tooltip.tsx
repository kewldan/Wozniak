type Entry = { label: string; value: string; note?: string };

function Content<Point>({
  active,
  payload,
  describe,
}: {
  active?: boolean;
  payload?: readonly { payload?: unknown }[];
  describe: (point: Point) => Entry;
}) {
  const point = payload?.[0]?.payload as Point | undefined;
  if (!active || !point) return null;
  const { label, value, note } = describe(point);
  return (
    <div className="bg-popover text-popover-foreground rounded-md border px-2 py-1 text-xs shadow-lg">
      <span className="font-semibold tabular-nums">{value}</span>
      <span className="text-muted-foreground"> · {label}</span>
      {note && <div>{note}</div>}
    </div>
  );
}

/**
 * Tooltip placed right under a chart of the given height, so that it hides
 * neither the line nor the hovered point. It stays within the chart's width
 * and never takes the pointer.
 */
export function chartTooltip<Point>(
  height: number,
  describe: (point: Point) => Entry,
) {
  return {
    isAnimationActive: false,
    position: { y: height + 2 },
    allowEscapeViewBox: { x: false, y: true },
    wrapperStyle: { zIndex: 20, pointerEvents: "none" },
    content: <Content describe={describe} />,
  } as const;
}
