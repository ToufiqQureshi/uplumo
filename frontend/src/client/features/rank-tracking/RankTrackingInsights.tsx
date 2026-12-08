import { useMemo } from "react";
import type { RankTrackingRow } from "@/types/schemas/rank-tracking";
import { AIOverviewSummary } from "./AIOverviewSummary";
import { DomainReportCard } from "./DomainReportCard";
import { RankTrackingOverview } from "./RankTrackingOverview";

/**
 * RankTrackingInsights is everything above the keyword table: the Day-1
 * domain report, the position chart and the AI Overview summary.
 */
export function RankTrackingInsights({
  projectId,
  configId,
  domain,
  device,
  rows,
  onKeywordsAdded,
}: {
  projectId: string;
  configId: string;
  domain: string;
  device: "desktop" | "mobile";
  rows: RankTrackingRow[] | undefined;
  onKeywordsAdded: (result: {
    added: number;
    checkTriggered: boolean;
    checkScheduledSoon: boolean;
  }) => void;
}) {
  const tracked = useMemo(
    () => new Set((rows ?? []).map((r) => r.keyword.toLowerCase())),
    [rows],
  );
  return (
    <>
      <DomainReportCard
        projectId={projectId}
        configId={configId}
        domain={domain}
        trackedKeywords={tracked}
        onKeywordsAdded={onKeywordsAdded}
      />
      {(rows?.length ?? 0) > 0 && (
        <RankTrackingOverview
          device={device}
          projectId={projectId}
          configId={configId}
        />
      )}
      {rows && (
        <AIOverviewSummary rows={rows} device={device} domain={domain} />
      )}
    </>
  );
}
