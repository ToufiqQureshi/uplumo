import { useQuery } from "@tanstack/react-query";
import { sortBy } from "remeda";
import { Link } from "@tanstack/react-router";
import { CardShell } from "@/client/components/CardShell";
import { StatTile } from "@/client/components/StatTile";
import { Button } from "@/client/components/ui/button";
import {
  EmptyCardBody,
  formatDay,
  moreDetailsClass,
  StatGridSkeleton,
} from "@/client/features/dashboard/cardParts";
import {
  getLatestRankResults,
  getRankTrackingConfigSummaries,
} from "@/client/features/rank-tracking/rankTrackingApi";

const count = new Intl.NumberFormat("en-US");

function LoadError({ what }: { what: string }) {
  return (
    <p className="text-sm text-muted-foreground">
      Couldn&rsquo;t load {what}. Try again shortly.
    </p>
  );
}

/** Tracked keywords from the first active tracker: where you rank now. */
export function RankTrackingCard({ projectId }: { projectId: string }) {
  const summariesQuery = useQuery({
    queryKey: ["dashboardRankSummaries", projectId],
    queryFn: () => getRankTrackingConfigSummaries({ data: { projectId } }),
  });
  const config = summariesQuery.data?.find(
    (item) => item.isActive && item.keywordCount > 0,
  );
  const resultsQuery = useQuery({
    queryKey: ["dashboardRankResults", projectId, config?.id],
    queryFn: () =>
      getLatestRankResults({
        data: { projectId, configId: config!.id, comparePeriod: "7d" },
      }),
    enabled: Boolean(config),
  });
  const action = (
    <Link
      to="/p/$projectId/rank-tracking"
      params={{ projectId }}
      className={moreDetailsClass}
    >
      More details
    </Link>
  );

  if (summariesQuery.isError || resultsQuery.isError) {
    return (
      <CardShell title="Rank tracking" action={action}>
        <LoadError what="your rankings" />
      </CardShell>
    );
  }
  if (!summariesQuery.data || (config && !resultsQuery.data)) {
    return (
      <CardShell title="Rank tracking" action={action}>
        <StatGridSkeleton />
      </CardShell>
    );
  }
  if (!config || !resultsQuery.data) {
    return (
      <CardShell title="Rank tracking">
        <EmptyCardBody
          message="Track the keywords that bring you customers and see your Google position change every week."
          cta={
            <Button
              size="lg"
              nativeButton={false}
              render={
                <Link to="/p/$projectId/rank-tracking" params={{ projectId }} />
              }
            >
              Track keywords
            </Button>
          }
        />
      </CardShell>
    );
  }

  const device = config.devices === "mobile" ? "mobile" : "desktop";
  const rows = resultsQuery.data.rows.map((row) => ({
    keyword: row.keyword,
    position: row[device].position,
    previous: row[device].previousPosition,
  }));
  const ranked = rows.filter((row) => row.position !== null);
  const topTen = ranked.filter((row) => (row.position ?? 101) <= 10).length;
  const shown = sortBy(rows, (row) => row.position ?? 1000).slice(0, 5);
  return (
    <CardShell
      title="Rank tracking"
      stamp={`${config.domain} · ${device}${
        config.lastCheckedAt
          ? ` · checked ${formatDay(config.lastCheckedAt)}`
          : ""
      }`}
      action={action}
    >
      <div className="grid grid-cols-2 gap-3">
        <StatTile label="Tracked" value={count.format(rows.length)} />
        <StatTile label="In top 10" value={count.format(topTen)} />
      </div>
      <ul className="mt-4 space-y-2">
        {shown.map((row) => (
          <li
            key={row.keyword}
            className="flex items-center justify-between gap-2 text-sm"
          >
            <span className="truncate">{row.keyword}</span>
            <span className="shrink-0 tabular-nums text-muted-foreground">
              {row.position === null ? "not in results" : `#${row.position}`}
              {row.position !== null &&
              row.previous !== null &&
              row.previous !== row.position
                ? row.previous > row.position
                  ? ` ▲${row.previous - row.position}`
                  : ` ▼${row.position - row.previous}`
                : ""}
            </span>
          </li>
        ))}
      </ul>
    </CardShell>
  );
}
