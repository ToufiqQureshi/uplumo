import { useInfiniteQuery } from "@tanstack/react-query";
import { CardShell } from "@/client/components/CardShell";
import { QueryError } from "@/client/components/QueryState";
import { Button } from "@/client/components/ui/button";
import { analyticsClicksQueryOptions } from "./analyticsApi";
import { actionLabel, displayPath } from "./presentation";

// Taps the tracker records on tel:, sms:, mailto: and WhatsApp links. They
// carry no destination on purpose: the number or address is never sent.
const contactActions = new Set([
  "whatsapp_click",
  "call_click",
  "sms_click",
  "email_click",
]);

/**
 * What a click led to, in plain words: "Phone call", "Form",
 * "calendly.com/demo", or the tagged button's name and where it points.
 */
function destinationLabel(row: {
  name: string;
  host: string;
  path: string;
  type: string;
}): string {
  if (contactActions.has(row.name)) return actionLabel(row.name);
  const where =
    row.type === "unknown" ? "" : `${row.host}${displayPath(row.path)}`;
  if (row.name === "outbound_click" || row.name === "file_download")
    return where || actionLabel(row.name);
  return where ? `${row.name} → ${where}` : row.name;
}

/**
 * Links and buttons visitors clicked: other websites, downloads, calls,
 * emails and WhatsApp, with the page they clicked on.
 */
export function ClickDestinationsCard({
  projectId,
  range,
}: {
  projectId: string;
  range: { from: string; to: string };
}) {
  const report = useInfiniteQuery(
    analyticsClicksQueryOptions(projectId, range),
  );
  const rows = report.data?.pages.flatMap((page) => page.rows) ?? [];
  return (
    <CardShell title="Where they went">
      {report.isPending ? (
        <p role="status" className="text-sm text-muted-foreground">
          Loading clicks…
        </p>
      ) : null}
      {report.isError ? (
        <QueryError
          error={report.error}
          fallback="Could not load clicks."
          onRetry={() => void report.refetch()}
          isRetrying={report.isFetching}
        />
      ) : null}
      {!report.isPending && !report.isError && rows.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          No clicks on links or contact buttons in this period.
        </p>
      ) : null}
      {rows.length > 0 ? (
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-xs text-muted-foreground">
              <th scope="col" className="pb-2 pr-3 font-normal">
                Clicked
              </th>
              <th scope="col" className="pb-2 pr-3 font-normal">
                On page
              </th>
              <th scope="col" className="pb-2 text-right font-normal">
                Clicks
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr
                key={JSON.stringify([
                  row.page,
                  row.name,
                  row.host,
                  row.path,
                  row.type,
                ])}
                className="border-t border-border"
              >
                <td className="max-w-0 truncate py-2 pr-3">
                  {destinationLabel(row)}
                </td>
                <td className="max-w-0 truncate py-2 pr-3 font-mono text-xs text-muted-foreground">
                  {displayPath(row.page)}
                </td>
                <td className="py-2 text-right tabular-nums">
                  {row.clicks.toLocaleString()}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : null}
      {report.hasNextPage ? (
        <Button
          className="mt-4 self-start"
          variant="outline"
          size="sm"
          disabled={report.isFetchingNextPage}
          onClick={() => void report.fetchNextPage()}
        >
          {report.isFetchingNextPage ? "Loading…" : "Show more"}
        </Button>
      ) : null}
      {report.data?.pages.length === 1000 && report.data.pages[999].hasMore ? (
        <p className="mt-3 text-xs text-muted-foreground">
          This report reached its paging limit. Choose a shorter date range to
          explore more destinations.
        </p>
      ) : null}
    </CardShell>
  );
}
