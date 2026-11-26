import type { AnalyticsSummary } from "@/client/features/analytics/analyticsApi";

/**
 * Extract the leadVisitors count from AI channel in sourceLeads.
 * Returns 0 if the AI channel row is not found or sourceLeads is empty.
 */
export function aiLeadVisitors(
  sourceLeads: AnalyticsSummary["sourceLeads"],
): number {
  return sourceLeads.find((row) => row.channel === "ai")?.leadVisitors ?? 0;
}
