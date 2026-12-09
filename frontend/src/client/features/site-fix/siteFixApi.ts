import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

const platformSchema = z.enum(["webflow", "wix", "shopify"]);
export type Platform = z.infer<typeof platformSchema>;

const connectionSchema = z.object({
  platform: platformSchema,
  siteId: z.string(),
  siteName: z.string(),
  siteUrl: z.string(),
  connectedAt: z.string(),
  canPublish: z.boolean(),
});

const rangesSchema = z.object({
  titleMin: z.number(),
  titleMax: z.number(),
  descriptionMin: z.number(),
  descriptionMax: z.number(),
  titleLimit: z.number(),
  descriptionLimit: z.number(),
});
export type Ranges = z.infer<typeof rangesSchema>;

const statusSchema = z.object({
  ranges: rangesSchema,
  allowed: z.boolean(),
  platforms: z.array(platformSchema),
  connection: connectionSchema.nullable(),
});
export type SiteFixStatus = z.infer<typeof statusSchema>;

const siteSchema = z.object({
  id: z.string(),
  name: z.string(),
  url: z.string(),
});

const pageSchema = z.object({
  id: z.string(),
  name: z.string(),
  path: z.string(),
  url: z.string(),
  title: z.string(),
  description: z.string(),
  seoTitle: z.string(),
  editable: z.boolean(),
  issues: z.array(z.string()),
});
export type FixPage = z.infer<typeof pageSchema>;

const fixSchema = z.object({
  id: z.string(),
  platform: z.string(),
  pageId: z.string(),
  pagePath: z.string(),
  field: z.enum(["title", "description"]),
  oldValue: z.string(),
  newValue: z.string(),
  status: z.enum(["applied", "undone"]),
  appliedAt: z.string(),
  undoneAt: z.string().nullable(),
});

const base = (projectId: string, action: string) =>
  `/api/v1/projects/${encodeURIComponent(projectId)}/site-fix/${action}`;

export const siteFixKeys = {
  status: (projectId: string) => ["site-fix", projectId, "status"] as const,
  pages: (projectId: string) => ["site-fix", projectId, "pages"] as const,
  history: (projectId: string) => ["site-fix", projectId, "history"] as const,
};

// None of these spend credits: they call the customer's own platform account.
export const siteFixApi = {
  status: (projectId: string) =>
    apiRequest(base(projectId, "status"), statusSchema, "POST", {}),
  sites: (projectId: string, platform: Platform, token: string) =>
    apiRequest(
      base(projectId, "sites"),
      z.object({ sites: z.array(siteSchema) }),
      "POST",
      { platform, token },
    ),
  connect: (
    projectId: string,
    input: { platform: Platform; token: string; siteId: string },
  ) => apiRequest(base(projectId, "connect"), connectionSchema, "POST", input),
  disconnect: (projectId: string) =>
    apiRequest(
      base(projectId, "disconnect"),
      z.object({ ok: z.boolean() }),
      "POST",
      {},
    ),
  pages: (projectId: string) =>
    apiRequest(
      base(projectId, "pages"),
      z.object({ pages: z.array(pageSchema) }),
      "POST",
      {},
    ),
  apply: (
    projectId: string,
    input: { pageId: string; title?: string; description?: string },
  ) =>
    apiRequest(
      base(projectId, "apply"),
      z.object({ page: pageSchema, fixes: z.array(fixSchema) }),
      "POST",
      input,
    ),
  undo: (projectId: string, fixId: string) =>
    apiRequest(base(projectId, "undo"), fixSchema, "POST", { fixId }),
  publish: (projectId: string) =>
    apiRequest(
      base(projectId, "publish"),
      z.object({ ok: z.boolean() }),
      "POST",
      {},
    ),
  history: (projectId: string) =>
    apiRequest(
      base(projectId, "history"),
      z.object({ fixes: z.array(fixSchema) }),
      "POST",
      {},
    ),
};

export const PLATFORM_NAMES: Record<Platform, string> = {
  webflow: "Webflow",
  wix: "Wix",
  shopify: "Shopify",
};

const ISSUE_TEXT: Record<string, string> = {
  "missing-title": "No title",
  "title-too-long": "Title too long",
  "title-too-short": "Title too short",
  "missing-meta-description": "No description",
  "meta-description-too-long": "Description too long",
  "meta-description-too-short": "Description too short",
};

export function issueText(issue: string) {
  return ISSUE_TEXT[issue] ?? issue;
}

/** Characters counted like the server (code points), so "चाय" is 3, not 9
 *  bytes. */
export function charCount(text: string) {
  let n = 0;
  for (const _ of text.trim()) n++;
  return n;
}

/** The fields that changed, trimmed, ready to send; null when nothing did. */
export function changedFields(
  page: Pick<FixPage, "seoTitle" | "description">,
  title: string,
  description: string,
): { title?: string; description?: string } | null {
  const out: { title?: string; description?: string } = {};
  const t = title.trim().replace(/\s+/g, " ");
  const d = description.trim().replace(/\s+/g, " ");
  if (t && t !== page.seoTitle) out.title = t;
  if (d && d !== page.description) out.description = d;
  return Object.keys(out).length > 0 ? out : null;
}
