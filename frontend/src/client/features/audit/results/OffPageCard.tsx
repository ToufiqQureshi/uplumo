import { useRef } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { getBacklinksOverview } from "@/client/features/backlinks/backlinksApi";
import { BACKLINKS_QUERY_STALE_TIME_MS } from "@/client/features/backlinks/useBacklinksPageData";
import { CreditCostHint } from "@/client/features/billing/credits/CreditCostHint";
import { ApiError } from "@/client/lib/uplumoApi";
import { defaultScopeForInput } from "@/shared/researchScope";
import { Button } from "@/client/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import { extractHostname, formatDate } from "@/client/features/audit/shared";

const numberFormat = new Intl.NumberFormat("en");

/**
 * Off-page SEO for the audited site: who links to it. Opening the audit only
 * reads the backlink summary we already bought (free); with nothing cached it
 * offers "Check backlinks", which buys it once (summary + one-year trend, two
 * DataForSEO calls) after the customer sees the cost. Shares its cache and
 * query with the Backlinks page, so one purchase serves both. Hidden on plans
 * without Backlinks.
 */
export function OffPageCard({
  projectId,
  startUrl,
}: {
  projectId: string;
  startUrl: string;
}) {
  const target = extractHostname(startUrl);
  const scope = defaultScopeForInput(target);
  const queryClient = useQueryClient();
  const queryKey = ["backlinksOverview", projectId, scope, target] as const;
  const nextPurchase = useRef<typeof queryKey | null>(null);
  const query = useQuery({
    queryKey,
    enabled: target !== "",
    // Paid endpoint: never retried or refetched on its own (CLAUDE.md §3).
    retry: false,
    refetchOnReconnect: false,
    refetchOnWindowFocus: false,
    staleTime: BACKLINKS_QUERY_STALE_TIME_MS,
    queryFn: ({ queryKey: currentKey }) => {
      const approved = nextPurchase.current?.every(
        (part, index) => part === currentKey[index],
      );
      nextPurchase.current = null;
      return getBacklinksOverview({
        projectId,
        target,
        scope,
        cachedOnly: !approved,
      });
    },
  });

  const code = query.error instanceof ApiError ? query.error.code : null;
  if (target === "" || code === "payment_required") return null;

  const summary = query.data?.summary;
  const stats: Array<[string, number]> = [];
  if (summary) {
    for (const [label, value] of [
      ["Referring domains", summary.referringDomains],
      ["Backlinks", summary.backlinks],
      ["Domain rank", summary.rank],
      ["New referring domains", summary.newReferringDomains],
      ["Lost referring domains", summary.lostReferringDomains],
      ["Links to broken pages", summary.brokenBacklinks],
    ] as const) {
      if (value !== null) stats.push([label, value]);
    }
  }

  return (
    <Card size="sm">
      <CardHeader>
        <CardTitle className="font-medium">
          Off-page: links to {target}
        </CardTitle>
        <CardDescription>
          Links to your site from the DataForSEO backlink index.
        </CardDescription>
        {query.data ? (
          <CardAction>
            <Button
              size="xs"
              variant="ghost"
              render={
                <Link
                  to="/p/$projectId/backlinks"
                  params={{ projectId }}
                  search={{ target, scope }}
                />
              }
            >
              Open report
            </Button>
          </CardAction>
        ) : null}
      </CardHeader>
      <CardContent>
        {query.data ? (
          <div className="space-y-2">
            <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3">
              {stats.map(([label, value]) => (
                <div key={label}>
                  <dt className="text-xs text-muted-foreground">{label}</dt>
                  <dd className="text-lg font-semibold tabular-nums">
                    {numberFormat.format(value)}
                  </dd>
                </div>
              ))}
            </dl>
            {summary?.brokenBacklinks ? (
              <p className="text-xs text-muted-foreground">
                Links to broken pages waste the trust they carry: redirect those
                URLs to the closest live page (see Open report).
              </p>
            ) : null}
            <p className="text-xs text-muted-foreground">
              Checked {formatDate(query.data.fetchedAt)}
            </p>
          </div>
        ) : query.isFetching ? (
          <p className="text-sm text-muted-foreground">Loading…</p>
        ) : (
          <div className="flex flex-wrap items-center gap-3">
            <Button
              type="button"
              size="sm"
              onClick={() => {
                // Spend permission belongs to one request for this target.
                if (queryClient.getQueryState(queryKey)?.fetchStatus !== "idle")
                  return;
                nextPurchase.current = queryKey;
                void query.refetch({ cancelRefetch: false });
              }}
            >
              Check backlinks
            </Button>
            <CreditCostHint feature="backlinks" action="overview" />
            {code && code !== "refresh_required" ? (
              <p role="alert" className="w-full text-sm text-destructive">
                {query.error?.message}
              </p>
            ) : null}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
