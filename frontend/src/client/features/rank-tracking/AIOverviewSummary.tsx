import { Sparkles } from "lucide-react";
import type { RankTrackingRow } from "@/types/schemas/rank-tracking";
import { AI_OVERVIEW_UNREAD, summarizeAIOverviews } from "./aiOverview";

/**
 * AIOverviewSummary says how many tracked keywords show a Google AI Overview
 * and how many of those cite the customer's site. Hidden until a check has
 * seen at least one overview.
 */
export function AIOverviewSummary({
  rows,
  device,
  domain,
}: {
  rows: RankTrackingRow[];
  device: "desktop" | "mobile";
  domain: string;
}) {
  const { shown, read, cited, topSources } = summarizeAIOverviews(
    rows,
    device,
    domain,
  );
  if (shown === 0) return null;
  return (
    <div className="mx-4 mb-3 flex flex-wrap items-center gap-x-4 gap-y-1 rounded-md border px-3 py-2 text-sm">
      <span className="inline-flex items-center gap-1.5 font-medium">
        <Sparkles className="size-4" />
        Google AI Overview
      </span>
      <span>
        Shows on <strong>{shown}</strong> of your keywords
        {read > 0 && (
          <>
            {" "}
            · cites you on{" "}
            <strong className={cited > 0 ? "text-success" : "text-warning"}>
              {cited}
            </strong>
            {read < shown && ` of ${read} with readable sources`}
          </>
        )}
      </span>
      {read < shown && (
        <span className="text-muted-foreground" title={AI_OVERVIEW_UNREAD}>
          Sources not readable on {shown - read}
        </span>
      )}
      {topSources.length > 0 && (
        <span className="text-muted-foreground">
          Cited instead:{" "}
          {topSources.map((s) => `${s.domain} (${s.keywords})`).join(", ")}
        </span>
      )}
    </div>
  );
}
