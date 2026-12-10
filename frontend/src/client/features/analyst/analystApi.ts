import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

const itemSchema = z.object({
  kind: z.string(),
  title: z.string(),
  detail: z.string(),
  path: z.string(),
  impactClicks: z.number().optional(),
});

const numberSchema = z.object({
  label: z.string(),
  value: z.number(),
  previous: z.number().nullable(),
  source: z.string(),
});

const briefSchema = z.object({
  week: z.string(),
  projectName: z.string(),
  generatedAt: z.string(),
  periodStart: z.string(),
  periodEnd: z.string(),
  headline: z.string(),
  numbers: z.array(numberSchema),
  actions: z.array(itemSchema),
  wins: z.array(itemSchema),
  watch: z.array(itemSchema),
  sources: z.object({
    searchConsole: z.boolean(),
    analytics: z.boolean(),
    rankings: z.boolean(),
    opportunities: z.boolean(),
    audit: z.boolean(),
  }),
  empty: z.boolean(),
});
export type Brief = z.infer<typeof briefSchema>;
export type BriefItem = z.infer<typeof itemSchema>;
type BriefNumber = z.infer<typeof numberSchema>;

const recordSchema = z.object({
  id: z.string(),
  week: z.string(),
  trigger: z.enum(["schedule", "preview"]),
  status: z.enum(["pending", "sent", "skipped", "failed", "ready"]),
  brief: briefSchema.nullable(),
  error: z.string(),
  createdAt: z.string(),
  sentAt: z.string().nullable(),
});

const overviewSchema = z.object({
  available: z.boolean(),
  allowed: z.boolean(),
  schedule: z.object({
    enabled: z.boolean(),
    weekday: z.number().int().min(0).max(6),
    recipients: z.array(z.string()),
    replyTo: z.string(),
    nextSendAt: z.string().nullable(),
  }),
  latest: recordSchema.nullable(),
  history: z.array(recordSchema),
  // The GrowMy add-on; null when billing is not set up on this server.
  addOn: z
    .object({
      active: z.boolean(),
      activeUntil: z.string().nullable(),
      creditsLeft: z.number(),
      unlimited: z.boolean(),
    })
    .nullable()
    .optional(),
});
export type AnalystOverview = z.infer<typeof overviewSchema>;

function path(projectId: string, action: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/analyst/${action}`;
}

export const analystKey = (projectId: string) =>
  ["analyst", projectId] as const;

/** Schedule and stored briefs. Reads rows only. */
export function getOverview(projectId: string) {
  return apiRequest(path(projectId, "overview"), overviewSchema, "POST", {});
}

/** Saves the weekly email. Sends nothing now. */
export function saveSchedule(
  projectId: string,
  input: { enabled: boolean; weekday: number; recipients: string[] },
) {
  return apiRequest(path(projectId, "schedule"), overviewSchema, "POST", input);
}

/** Writes this week's brief from free reads (0 credits). A preview from the
 *  last hour is returned again. */
export function previewBrief(projectId: string) {
  return apiRequest(path(projectId, "preview"), recordSchema, "POST", {});
}

export const WEEKDAYS = [
  "Sunday",
  "Monday",
  "Tuesday",
  "Wednesday",
  "Thursday",
  "Friday",
  "Saturday",
] as const;

/** "1,240" for whole numbers. */
export function formatCount(value: number) {
  return Math.round(value).toLocaleString("en-US");
}

/** The change against the earlier period, e.g. "+24%", or null when there
 *  is nothing to compare with. */
export function formatChange(n: BriefNumber): string | null {
  if (n.previous == null || n.previous <= 0) return null;
  const share = Math.round(((n.value - n.previous) / n.previous) * 100);
  return `${share > 0 ? "+" : ""}${share}%`;
}

function shortDay(d: string, year: boolean) {
  return new Date(`${d}T00:00:00Z`).toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    ...(year ? { year: "numeric" } : {}),
    timeZone: "UTC",
  });
}

/** "6 Nov to 3 Dec 2026" in UTC. */
export function formatPeriod(start: string, end: string) {
  return `${shortDay(start, false)} to ${shortDay(end, true)}`;
}
