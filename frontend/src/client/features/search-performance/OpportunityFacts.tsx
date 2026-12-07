import { Badge } from "@/client/components/ui/badge";
import {
  formatClicks,
  formatCount,
  formatPercent,
  formatPosition,
} from "@/client/features/search-performance/opportunities";
import type { Opportunity } from "@/client/features/search-performance/opportunitiesApi";

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-24">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-sm font-medium tabular-nums">{value}</dd>
    </div>
  );
}

/** The hosts a subdomain warning names, with the clicks Google sent to each. */
function Hosts({ item }: { item: Opportunity }) {
  return (
    <ul className="space-y-0.5 text-sm">
      {(item.metrics.hosts ?? []).map((host) => (
        <li key={host.host} className="break-all">
          {host.host}{" "}
          <span className="text-muted-foreground tabular-nums">
            ({formatCount(host.clicks)} clicks)
          </span>
        </li>
      ))}
    </ul>
  );
}

/** A page that dropped out of Google has no position or impressions to show:
 *  only the clicks it used to get and gets now. */
function DroppedStats({ item }: { item: Opportunity }) {
  return (
    <dl className="flex flex-wrap gap-x-6 gap-y-2">
      <Stat
        label="Clicks before"
        value={formatCount(item.metrics.clicksByWindow?.[0] ?? 0)}
      />
      <Stat label="Clicks now" value={formatCount(item.metrics.clicks)} />
    </dl>
  );
}

function SearchStats({ item }: { item: Opportunity }) {
  const { metrics, enrichment } = item;
  const showTarget =
    metrics.targetPosition !== undefined &&
    metrics.targetPosition !== metrics.position &&
    item.kind !== "decay";
  return (
    <dl className="flex flex-wrap gap-x-6 gap-y-2">
      <Stat
        label="Extra clicks a month"
        value={`about ${formatClicks(item.impactClicks)}`}
      />
      {item.kind !== "decay" ? (
        <Stat
          label="Position"
          value={
            showTarget
              ? `${formatPosition(metrics.position)} → ${formatPosition(metrics.targetPosition ?? 0)}`
              : formatPosition(metrics.position)
          }
        />
      ) : null}
      <Stat
        label={`Impressions (${metrics.windowDays} days)`}
        value={formatCount(metrics.impressions)}
      />
      <Stat label="Clicks" value={formatCount(metrics.clicks)} />
      {item.kind === "ctr_gap" && metrics.expectedCtr ? (
        <Stat
          label="Click rate"
          value={`${formatPercent(metrics.ctr)} vs ${formatPercent(metrics.expectedCtr)}`}
        />
      ) : null}
      {enrichment?.volume != null ? (
        <Stat label="Searches a month" value={formatCount(enrichment.volume)} />
      ) : null}
      {enrichment?.difficulty != null ? (
        <Stat label="Difficulty" value={`${enrichment.difficulty} / 100`} />
      ) : null}
      {enrichment?.intent ? (
        <Stat label="Intent" value={enrichment.intent} />
      ) : null}
    </dl>
  );
}

/** The strongest searches a grouped card adds up, and how many more there are. */
function GroupedSearches({ item }: { item: Opportunity }) {
  const listed = item.metrics.queries ?? [];
  const more = (item.metrics.queryCount ?? 0) - listed.length;
  if (listed.length < 2) return null;
  return (
    <div className="space-y-1">
      <p className="text-sm text-muted-foreground">
        Strongest searches on this page:
      </p>
      <ul className="space-y-0.5 text-sm">
        {listed.map((row) => (
          <li key={row.query} className="break-words">
            {row.query}{" "}
            <span className="text-muted-foreground tabular-nums">
              ({formatCount(row.impressions)} impressions, position{" "}
              {formatPosition(row.position)})
            </span>
          </li>
        ))}
      </ul>
      {more > 0 ? (
        <p className="text-xs text-muted-foreground">
          and {formatCount(more)} more
        </p>
      ) : null}
    </div>
  );
}

/** What the card tells about the search: its numbers, the searches behind it,
 *  who ranks above and what Google shows. Only what the data holds is shown. */
export function OpportunityFacts({ item }: { item: Opportunity }) {
  const { metrics, enrichment } = item;
  const features = [
    enrichment?.features.peopleAlsoAsk ? "People Also Ask" : null,
    enrichment?.features.featuredSnippet ? "Featured snippet" : null,
    enrichment?.features.aiOverview ? "AI Overview" : null,
  ].filter((value): value is string => value !== null);
  const above = (enrichment?.topResults ?? [])
    .filter((result) => result.domain)
    .slice(0, 3);
  return (
    <>
      {item.kind === "foreign_hosts" ? (
        <Hosts item={item} />
      ) : item.kind === "dropped_page" ? (
        <DroppedStats item={item} />
      ) : (
        <SearchStats item={item} />
      )}
      <GroupedSearches item={item} />
      {metrics.fallbackCurve ? (
        <p className="text-xs text-muted-foreground">
          Estimated with typical click rates: your site has too few searches at
          this position to measure its own.
        </p>
      ) : null}
      {above.length > 0 ? (
        <p className="text-sm">
          <span className="text-muted-foreground">Ranking above you: </span>
          {above.map((result) => result.domain).join(", ")}
        </p>
      ) : null}
      {features.length > 0 ? (
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="text-sm text-muted-foreground">Google shows:</span>
          {features.map((feature) => (
            <Badge key={feature} variant="outline">
              {feature}
            </Badge>
          ))}
        </div>
      ) : null}
    </>
  );
}
