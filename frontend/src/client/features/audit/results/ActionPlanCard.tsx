import { useMemo } from "react";
import { AUDIT_OWNER_LABELS } from "@/shared/audit-issue-owners";
import type { AuditResultsData } from "@/client/features/audit/results/types";
import { SeverityBadge } from "@/client/features/audit/shared";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { buildActionPlan, scopeLabel } from "./actionPlan";

/**
 * "Fix these first": the few fixes worth the most, each with who does it and
 * how. A site-wide setting comes before a long list of small page fixes,
 * because one change clears it everywhere. Hidden when nothing needs fixing.
 */
export function ActionPlan({
  issues,
  pagesCrawled,
  onShowPages,
}: {
  issues: AuditResultsData["issues"];
  pagesCrawled: number;
  onShowPages: (issueType: string) => void;
}) {
  const plan = useMemo(
    () => buildActionPlan(issues, pagesCrawled),
    [issues, pagesCrawled],
  );
  if (plan.length === 0) return null;

  return (
    <section
      aria-labelledby="action-plan-title"
      className="border-b border-border"
    >
      <div className="px-4 pt-3 pb-1">
        <h2 id="action-plan-title" className="text-sm font-semibold">
          Fix these first
        </h2>
        <p className="text-xs text-muted-foreground">
          Start with crawler blocks and serious problems. The number of affected
          pages helps break down what to tackle next.
        </p>
      </div>
      <ol className="divide-y divide-border">
        {plan.map((item, index) => (
          <li key={item.issueType} className="flex gap-3 px-4 py-2.5">
            <span className="w-5 shrink-0 text-sm font-semibold tabular-nums text-muted-foreground">
              {index + 1}.
            </span>
            <div className="min-w-0 flex-1 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-sm font-medium">{item.title}</span>
                <SeverityBadge severity={item.severity}>
                  {item.severity}
                </SeverityBadge>
                {item.owners.map((owner) => (
                  <Badge key={owner} variant="outline">
                    {AUDIT_OWNER_LABELS[owner]}
                  </Badge>
                ))}
                <span className="text-xs text-muted-foreground">
                  {item.issueType === "ai-crawlers-blocked"
                    ? "robots.txt"
                    : scopeLabel(item)}
                </span>
              </div>
              <p className="text-sm text-foreground/80 max-w-prose">
                {item.howToFix}
              </p>
            </div>
            <Button
              type="button"
              size="xs"
              variant="ghost"
              className="shrink-0 self-start"
              aria-label={`Show pages: ${item.title}`}
              onClick={() => onShowPages(item.issueType)}
            >
              Show pages
            </Button>
          </li>
        ))}
      </ol>
    </section>
  );
}
