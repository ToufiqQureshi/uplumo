import { cn } from "cn";
import type { Insight } from "./ga4Insights";

const TONE_DOT: Record<Insight["tone"], string> = {
  good: "bg-success",
  bad: "bg-destructive",
  info: "bg-muted-foreground",
};

export function InsightsCard({
  insights,
  title = "What changed on your website",
}: {
  insights: Insight[];
  title?: string;
}) {
  if (insights.length === 0) return null;
  return (
    <section className="space-y-2 rounded-xl border bg-card p-4">
      <h2 className="text-sm font-semibold">{title}</h2>
      <ul className="space-y-1.5">
        {insights.map((insight) => (
          <li key={insight.text} className="flex gap-2 text-sm">
            <span
              aria-hidden
              className={cn(
                "mt-1.5 size-2 shrink-0 rounded-full",
                TONE_DOT[insight.tone],
              )}
            />
            {insight.text}
          </li>
        ))}
      </ul>
    </section>
  );
}
