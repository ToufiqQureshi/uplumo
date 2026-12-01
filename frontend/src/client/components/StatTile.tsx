import { cn } from "cn";
import { ComparedPeriods } from "@/client/components/ComparedPeriods";

/**
 * One metric: a mono uppercase label over a big serif number.
 *
 * `delta` compares the value with the previous period and shows the percent
 * change. It shows nothing when either side is missing or the previous value
 * is zero. `lowerIsBetter` colors a fall green, for numbers like bounce rate.
 * `deltaUnit="points"` is for rates stored as 0-1 fractions: 0.50 → 0.65
 * shows "▲ 15 pts", not "▲ 30%".
 */
export function StatTile({
  label,
  value,
  tone,
  delta,
  lowerIsBetter = false,
  deltaUnit = "percent",
  hint,
  compare,
}: {
  label: string;
  value: string;
  /** Colors the value, for counts that are good or bad news on their own. */
  tone?: "success" | "destructive";
  delta?: { current: number | null; previous: number | null };
  lowerIsBetter?: boolean;
  deltaUnit?: "percent" | "points";
  hint?: string;
  /** The current dates, the earlier value and its dates, shown under the
   *  value with a solid and a dashed mark. */
  compare?: {
    period: string;
    earlierValue: string | null;
    earlierPeriod: string;
  };
}) {
  const percent = !delta
    ? null
    : deltaUnit === "points"
      ? pointChange(delta.current, delta.previous)
      : percentChange(delta.current, delta.previous);
  const good = percent !== null && (lowerIsBetter ? percent < 0 : percent > 0);
  const bad = percent !== null && (lowerIsBetter ? percent > 0 : percent < 0);
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <p className="label-mono text-muted-foreground">{label}</p>
      <p
        className={cn(
          "font-serif text-5xl leading-none tabular-nums",
          tone === "success" && "text-success",
          tone === "destructive" && "text-destructive",
        )}
      >
        {value}
      </p>
      {percent === null ? null : (
        <p
          className={cn(
            "font-mono text-xs tabular-nums",
            good && "text-success",
            bad && "text-destructive",
          )}
        >
          {percent > 0 ? "▲ " : percent < 0 ? "▼ " : ""}
          {Math.abs(percent)}
          {deltaUnit === "points" ? " pts" : "%"}
        </p>
      )}
      {compare ? <ComparedPeriods {...compare} /> : null}
      {hint ? <p className="text-xs text-muted-foreground">{hint}</p> : null}
    </div>
  );
}

function pointChange(
  current: number | null,
  previous: number | null,
): number | null {
  if (current === null || previous === null) return null;
  return Math.round((current - previous) * 100);
}

function percentChange(
  current: number | null,
  previous: number | null,
): number | null {
  if (current === null || previous === null || previous <= 0) return null;
  return Math.round(((current - previous) / previous) * 100);
}
