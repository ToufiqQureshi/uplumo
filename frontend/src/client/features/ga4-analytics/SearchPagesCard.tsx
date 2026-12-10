import { useQuery } from "@tanstack/react-query";
import { Badge } from "@/client/components/ui/badge";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import { Skeleton } from "@/client/components/ui/skeleton";
import { formatDateRange } from "@/client/lib/dateWindows";
import { ApiError } from "@/client/lib/uplumoApi";
import {
  GA4_DISCONNECTED_CODES,
  SEARCH_PAGES_HIDDEN_CODES,
  ga4SearchPagesQueryOptions,
  type Ga4Dates,
  type Ga4SearchPage,
} from "./ga4Api";
import {
  NOTE_LABELS,
  analyseSearchPages,
  type SearchPageNote,
} from "./searchPages";

const NOTE_VARIANT: Record<SearchPageNote, "success" | "warning" | "info"> = {
  converts_well: "success",
  no_key_events: "warning",
  low_engagement: "warning",
  not_in_analytics: "info",
};

const countFormat = new Intl.NumberFormat(undefined, {
  maximumFractionDigits: 0,
});
const count = (value: number) => countFormat.format(value);
const percent = (value: number) => `${Math.round(value * 100)}%`;

function pagePath(url: string): string {
  try {
    const parsed = new URL(url);
    return `${parsed.pathname}${parsed.search}` || "/";
  } catch {
    return url;
  }
}

/** Google Search keywords -> the page they land on -> what those visitors
 *  did, for the pages with the most search clicks. Hidden when Search
 *  Console or Analytics is not connected. */
export function SearchPagesCard({
  projectId,
  dates,
}: {
  projectId: string;
  dates: Ga4Dates;
}) {
  const query = useQuery(ga4SearchPagesQueryOptions(projectId, dates));
  if (
    query.error instanceof ApiError &&
    [...SEARCH_PAGES_HIDDEN_CODES, ...GA4_DISCONNECTED_CODES].includes(
      query.error.code,
    )
  ) {
    return null;
  }
  if (query.isPending) return <Skeleton className="h-64" />;
  if (!query.data) {
    return (
      <p className="rounded-xl border px-4 py-6 text-sm text-muted-foreground">
        Couldn&rsquo;t join Search Console with Analytics. Try again shortly.
      </p>
    );
  }
  const data = query.data;
  if (data.pages.length === 0) return null;
  const { notes, summary } = analyseSearchPages(data);
  return (
    <Card>
      <CardHeader>
        <CardTitle>From Google search to results</CardTitle>
        <p className="text-xs text-muted-foreground">
          Your pages with the most Google search clicks, the searches behind
          them, and what those organic visitors did next.{" "}
          {formatDateRange(data.range)}, so both sources cover the same days
          (Search Console is about 3 days behind). Analytics doesn&rsquo;t say
          which search a visitor typed, so results are per page.
        </p>
      </CardHeader>
      <CardContent className="space-y-3">
        {summary.length > 0 ? (
          <ul className="list-disc space-y-1 pl-5 text-sm">
            {summary.map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
        ) : null}
        <div className="overflow-x-auto">
          <table className="w-full min-w-[640px] text-sm">
            <thead className="text-left text-xs text-muted-foreground">
              <tr className="border-b">
                <th className="py-2 pr-3 font-medium">Page and top searches</th>
                <th className="px-2 py-2 text-right font-medium">Clicks</th>
                <th className="px-2 py-2 text-right font-medium">Position</th>
                <th className="px-2 py-2 text-right font-medium">
                  Organic visits
                </th>
                <th className="px-2 py-2 text-right font-medium">Engaged</th>
                <th className="py-2 pl-2 text-right font-medium">Key events</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {data.pages.map((page) => (
                <PageRow
                  key={page.page}
                  page={page}
                  note={notes.get(page.page)}
                />
              ))}
            </tbody>
          </table>
        </div>
      </CardContent>
    </Card>
  );
}

function PageRow({
  page,
  note,
}: {
  page: Ga4SearchPage;
  note: SearchPageNote | undefined;
}) {
  const visits = page.visits;
  return (
    <tr className="align-top">
      <td className="max-w-80 py-2 pr-3">
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="truncate font-medium" title={page.page}>
            {pagePath(page.page)}
          </span>
          {note ? (
            <Badge size="sm" variant={NOTE_VARIANT[note]}>
              {NOTE_LABELS[note]}
            </Badge>
          ) : null}
        </div>
        {page.topQueries.length > 0 ? (
          <p className="truncate text-xs text-muted-foreground">
            {page.topQueries.map((q) => q.query).join(" · ")}
          </p>
        ) : null}
      </td>
      <td className="px-2 py-2 text-right tabular-nums">
        {count(page.clicks)}
      </td>
      <td className="px-2 py-2 text-right tabular-nums">
        {page.position.toFixed(1)}
      </td>
      <td className="px-2 py-2 text-right tabular-nums">
        {visits ? count(visits.sessions) : "—"}
      </td>
      <td className="px-2 py-2 text-right tabular-nums">
        {visits ? percent(visits.engagementRate) : "—"}
      </td>
      <td className="py-2 pl-2 text-right tabular-nums">
        {visits ? count(visits.keyEvents) : "—"}
      </td>
    </tr>
  );
}
