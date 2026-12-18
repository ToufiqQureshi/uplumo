import { useNavigate } from "@tanstack/react-router";
import { ArrowRight, MessageCircle } from "lucide-react";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import type { Finding } from "./growmyAgentApi";
import { findingLines } from "./growmyView";

// The report's findings: numbered actions, and short lists of wins and
// things to watch. Each one can open its screen or ask GrowMy about it.

export function FindingCard({
  n,
  finding,
  onAsk,
}: {
  n: number;
  finding: Finding;
  onAsk: (question: string) => void;
}) {
  const navigate = useNavigate();
  const lines = findingLines(finding);
  const impact = Math.round(finding.impactClicks ?? 0);
  return (
    <li className="flex gap-4 rounded-lg border p-4">
      <span
        aria-hidden
        className="flex size-7 shrink-0 items-center justify-center rounded-full bg-primary font-mono text-xs text-primary-foreground"
      >
        {n}
      </span>
      <div className="min-w-0 flex-1 space-y-2">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <p className="font-medium">{finding.title}</p>
          {impact > 0 ? (
            <Badge variant="secondary">
              ~{impact.toLocaleString("en-US")} click{impact === 1 ? "" : "s"} a
              month
            </Badge>
          ) : null}
        </div>
        {lines.detail ? (
          <p className="text-sm text-muted-foreground">{lines.detail}</p>
        ) : null}
        {lines.why ? (
          <p className="text-sm">
            <span className="font-medium">Why it matters: </span>
            {lines.why}
          </p>
        ) : null}
        {lines.next ? (
          <p className="text-sm">
            <span className="font-medium">Next step: </span>
            {lines.next}
          </p>
        ) : null}
        <div className="flex flex-wrap gap-2 pt-1">
          {finding.path ? (
            <Button
              size="sm"
              onClick={() => void navigate({ href: finding.path })}
            >
              Open <ArrowRight className="size-4" aria-hidden />
            </Button>
          ) : null}
          <Button
            size="sm"
            variant="outline"
            onClick={() => onAsk(`Tell me more about: ${finding.title}`)}
          >
            <MessageCircle className="size-4" aria-hidden /> Ask GrowMy
          </Button>
        </div>
      </div>
    </li>
  );
}

export function FindingList({
  title,
  icon,
  items,
  onAsk,
}: {
  title: string;
  icon: React.ReactNode;
  items: Finding[];
  onAsk: (question: string) => void;
}) {
  if (items.length === 0) return null;
  return (
    <section className="space-y-2">
      <h2 className="flex items-center gap-2 text-sm font-semibold">
        {icon}
        {title}
      </h2>
      <ul className="space-y-3">
        {items.map((f, i) => (
          <li key={`${f.title}-${i}`} className="space-y-0.5 text-sm">
            <p className="font-medium">{f.title}</p>
            {f.why || f.detail ? (
              <p className="text-muted-foreground">{f.why || f.detail}</p>
            ) : null}
            <button
              type="button"
              className="text-xs text-primary underline underline-offset-2"
              onClick={() => onAsk(`Tell me more about: ${f.title}`)}
            >
              Ask GrowMy
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
