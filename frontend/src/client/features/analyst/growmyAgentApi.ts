import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

// Go sends an empty list as null.
const list = <T extends z.ZodTypeAny>(item: T) =>
  z
    .array(item)
    .nullable()
    .transform((v) => v ?? []);

const findingSchema = z.object({
  group: z.enum(["action", "win", "watch"]),
  kind: z.string(),
  title: z.string(),
  detail: z.string(),
  path: z.string(),
  impactClicks: z.number().optional(),
  why: z.string(),
  next: z.string(),
});
export type Finding = z.infer<typeof findingSchema>;

const reportSchema = z.object({
  week: z.string(),
  generatedAt: z.string(),
  periodStart: z.string(),
  periodEnd: z.string(),
  headline: z.string(),
  summary: z.string(),
  numbers: list(
    z.object({
      label: z.string(),
      value: z.number(),
      previous: z.number().nullable(),
      source: z.string(),
    }),
  ),
  findings: list(findingSchema),
  trend: list(
    z.object({ date: z.string(), clicks: z.number(), impressions: z.number() }),
  ),
  audit: z
    .object({
      completedAt: z.string(),
      pages: z.number(),
      critical: z.number(),
      issues: list(
        z.object({
          title: z.string(),
          severity: z.string(),
          pages: z.number(),
        }),
      ),
    })
    .nullable(),
});
export type Report = z.infer<typeof reportSchema>;

const recordSchema = z.object({
  id: z.string(),
  week: z.string(),
  trigger: z.enum(["job", "owner"]),
  status: z.enum(["running", "ready", "failed"]),
  report: reportSchema.nullable(),
  credits: z.number(),
  error: z.string(),
  createdAt: z.string(),
});

const reportStateSchema = z.object({
  latest: recordSchema.nullable(),
  current: recordSchema.nullable(),
  canWrite: z.boolean(),
  available: z.boolean(),
  latestAuditAt: z.string().nullable().optional(),
});

const taskSchema = z.object({
  id: z.string(),
  kind: z.enum(["site_audit"]),
  status: z.enum(["proposed", "running", "done", "failed", "dismissed"]),
  reason: z.string(),
  refId: z.string(),
  error: z.string(),
  createdAt: z.string(),
  updatedAt: z.string(),
});
export type Task = z.infer<typeof taskSchema>;

const tasksSchema = z.object({ tasks: list(taskSchema) });

/** Both live under ["analyst", projectId], so a chat answer refreshes them. */
export const reportKey = (projectId: string) =>
  ["analyst", projectId, "report"] as const;
export const tasksKey = (projectId: string) =>
  ["analyst", projectId, "tasks"] as const;

function path(projectId: string, action: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/analyst/${action}`;
}

/** The report state. Free: rows only. */
export function getReport(projectId: string) {
  return apiRequest(path(projectId, "report"), reportStateSchema, "POST", {});
}

/**
 * Writes this week's report. Pays for one model call on GrowMy credits,
 * once per website per week; a second click returns the same report.
 */
export function writeReport(projectId: string) {
  return apiRequest(
    path(projectId, "report/write"),
    reportStateSchema,
    "POST",
    {},
  );
}

/** GrowMy's work. Free: rows and the audits' own status. */
export function getTasks(projectId: string) {
  return apiRequest(path(projectId, "tasks"), tasksSchema, "POST", {});
}

/** Starts the approved work. A site audit costs no credits. */
export function approveTask(projectId: string, id: string) {
  return apiRequest(path(projectId, "tasks/approve"), tasksSchema, "POST", {
    id,
  });
}

export function dismissTask(projectId: string, id: string) {
  return apiRequest(path(projectId, "tasks/dismiss"), tasksSchema, "POST", {
    id,
  });
}
