import { apiRequest } from "@/client/lib/uplumoApi";
import { z } from "zod";

const reportPath = (projectId: string, suffix: string) =>
  `/api/v1/projects/${encodeURIComponent(projectId)}/rank-tracking/report/${suffix}`;

const domainReportSchema = z.object({
  domain: z.string(),
  locationCode: z.number(),
  languageCode: z.string(),
  totalKeywords: z.number().nullable(),
  keywords: z
    .array(
      z.object({
        keyword: z.string(),
        searchVolume: z.number().nullable(),
        position: z.number().nullable(),
        url: z.string(),
        change: z.enum(["", "new", "up", "down"]),
        traffic: z.number().nullable(),
        mapPack: z.number().nullable(),
        aiOverview: z.boolean(),
      }),
    )
    .nullable(),
  trend: z
    .array(
      z.object({
        month: z.string(),
        keywords: z.number(),
        top3: z.number(),
        top10: z.number(),
        traffic: z.number(),
        lost: z.number(),
      }),
    )
    .nullable(),
  competitors: z
    .array(
      z.object({
        domain: z.string(),
        sharedKeywords: z.number(),
        avgPosition: z.number(),
        top10: z.number(),
      }),
    )
    .nullable(),
  errors: z.array(z.string()),
  // Missing on reports stored before it existed.
  noData: z.boolean().optional().default(false),
});

const reportStateSchema = z.object({
  status: z.enum(["none", "pending", "ready", "failed"]),
  report: domainReportSchema.nullable(),
  fetchedAt: z.string().nullable(),
  error: z.string().nullable(),
  available: z.boolean(),
  fresh: z.boolean(),
  costCredits: z.number(),
});

export type DomainReport = z.infer<typeof domainReportSchema>;

/** getDomainReport reads the stored Day-1 report. It never buys anything. */
export async function getDomainReport({
  data,
}: {
  data: { projectId: string; configId: string };
}) {
  const { projectId, ...input } = data;
  return apiRequest(
    reportPath(projectId, "latest"),
    reportStateSchema,
    "POST",
    input,
  );
}

/**
 * generateDomainReport buys the report (three Labs tasks) unless a fresh one
 * is stored. maxCostCredits is the cost the user saw on the button.
 */
export async function generateDomainReport({
  data,
}: {
  data: { projectId: string; configId: string; maxCostCredits: number };
}) {
  const { projectId, ...input } = data;
  return apiRequest(
    reportPath(projectId, "generate"),
    reportStateSchema,
    "POST",
    input,
  );
}
