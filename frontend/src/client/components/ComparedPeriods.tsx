import { cn } from "cn";

/** A short line in the colour of a chart line, solid for this period and
 *  dashed for the earlier one, so a card and its chart read together. */
function LineMark({ dashed, color }: { dashed?: boolean; color?: string }) {
  return (
    <span
      aria-hidden
      data-line={dashed ? "dashed" : "solid"}
      className={cn(
        "inline-block w-5 shrink-0 border-t-2",
        dashed ? "border-dashed" : "border-solid",
      )}
      style={{ borderColor: color ?? "var(--muted-foreground)" }}
    />
  );
}

function Caption({
  text,
  dashed,
  color,
}: {
  text: string;
  dashed?: boolean;
  color?: string;
}) {
  return (
    <span className="flex items-center gap-1.5 text-xs text-muted-foreground tabular-nums">
      <LineMark dashed={dashed} color={color} />
      {text}
    </span>
  );
}

/** What goes under a metric's current value when it is compared with an
 *  earlier window: the current dates with a solid mark, then the earlier
 *  value with its own dates and a dashed mark. No earlier value shows a
 *  dash, never a zero. */
export function ComparedPeriods({
  period,
  earlierValue,
  earlierPeriod,
  color,
}: {
  period: string;
  earlierValue: string | null;
  earlierPeriod: string;
  color?: string;
}) {
  return (
    <div className="mt-1 space-y-2">
      <Caption text={period} color={color} />
      <div className="space-y-0.5">
        <p className="text-lg leading-none text-muted-foreground tabular-nums">
          {earlierValue ?? "—"}
        </p>
        <Caption
          dashed
          color={color}
          text={earlierValue === null ? "No earlier data" : earlierPeriod}
        />
      </div>
    </div>
  );
}
