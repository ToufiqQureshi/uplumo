import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

/**
 * Client for the shareable role reports of a finished audit. Creating, listing
 * and revoking links needs a session; reading a report needs only the link.
 * None of these calls buys anything from a provider.
 */

export const SHARE_ROLES = ["developer", "seo", "content"] as const;
export type ShareRole = (typeof SHARE_ROLES)[number];

export const SHARE_ROLE_LABELS: Record<ShareRole, string> = {
  developer: "Developer",
  seo: "SEO",
  content: "Content",
};

/** Choices within the Go handler's 1 to 90 day range. */
export const SHARE_EXPIRY_DAYS = [1, 7, 30, 90] as const;

const roleSchema = z.enum(SHARE_ROLES);

const createdShareSchema = z.object({
  id: z.string(),
  url: z.string(),
  role: roleSchema,
  expiresAt: z.string(),
});

const shareListSchema = z.object({
  shares: z.array(
    z.object({
      id: z.string(),
      role: roleSchema,
      createdAt: z.string(),
      expiresAt: z.string(),
    }),
  ),
});

const revokedSchema = z.object({ success: z.boolean() });

const roleReportSchema = z.object({
  role: roleSchema,
  audit: z.object({
    id: z.string(),
    startUrl: z.string(),
    startedAt: z.string(),
    completedAt: z.string().nullable(),
    pagesCrawled: z.number(),
    status: z.string(),
  }),
  summary: z.object({
    total: z.number(),
    critical: z.number(),
    warning: z.number(),
    info: z.number(),
  }),
  issues: z.array(
    z.object({
      type: z.string(),
      title: z.string(),
      severity: z.enum(["critical", "warning", "info"]),
      explanation: z.string(),
      howToFix: z.string(),
      snippet: z.string().optional(),
      evidence: z.array(
        z.object({
          pageUrl: z.string(),
          details: z.record(z.string(), z.unknown()),
        }),
      ),
      affectedUrls: z.array(z.string()),
      affectedUrlCount: z.number(),
    }),
  ),
  passed: z.array(z.string()),
  // Lighthouse checks, developer report only. Older servers omit it.
  pageSpeed: z
    .array(
      z.object({
        url: z.string(),
        strategy: z.string(),
        performanceScore: z.number().nullable(),
        seoScore: z.number().nullable(),
        lcpMs: z.number().nullable(),
        cls: z.number().nullable(),
        inpMs: z.number().nullable(),
      }),
    )
    .default([]),
});

export type PublicRoleReport = z.infer<typeof roleReportSchema>;

function sharesPath(projectId: string, endpoint: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/audit/shares/${endpoint}`;
}

/** Creates a link for one role; the full link is only returned here. */
export function createAuditShare(input: {
  data: {
    projectId: string;
    auditId: string;
    role: ShareRole;
    expiresInDays: number;
  };
}) {
  const { projectId, ...body } = input.data;
  return apiRequest(
    sharesPath(projectId, "create"),
    createdShareSchema,
    "POST",
    body,
  );
}

/** Lists the audit's active links (not revoked, not expired). */
export function listAuditShares(input: {
  data: { projectId: string; auditId: string };
}) {
  return apiRequest(
    sharesPath(input.data.projectId, "list"),
    shareListSchema,
    "POST",
    { auditId: input.data.auditId },
  );
}

/** Revokes one link at once. */
export function revokeAuditShare(input: {
  data: { projectId: string; auditId: string; shareId: string };
}) {
  const { projectId, ...body } = input.data;
  return apiRequest(
    sharesPath(projectId, "revoke"),
    revokedSchema,
    "POST",
    body,
  );
}

/** Reads a shared report. An unknown, expired or revoked link is one 404. */
export function getPublicRoleReport(token: string) {
  return apiRequest(
    `/api/v1/public/audit-reports/${encodeURIComponent(token)}`,
    roleReportSchema,
  );
}
