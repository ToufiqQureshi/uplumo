import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";
import type { Layout } from "./reportLayout";

/** The most people one schedule emails; matches backend maxRecipients. */
const MAX_SCHEDULE_RECIPIENTS = 5;

const runSchema = z.object({
  month: z.string(),
  status: z.enum(["pending", "sent", "failed"]),
  sentAt: z.string().nullable(),
  reportId: z.string().nullable(),
});

const scheduleSchema = z.object({
  titlePrefix: z.string(),
  recipients: z.array(z.string()),
  replyTo: z.string(),
  enabled: z.boolean(),
  nextSendAt: z.string().nullable(),
  updatedAt: z.string(),
  runs: z.array(runSchema),
});

const stateSchema = z.object({
  available: z.boolean(),
  paid: z.boolean(),
  schedule: scheduleSchema.nullable(),
});
export type ReportScheduleState = z.infer<typeof stateSchema>;

function path(projectId: string, action: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/reports/schedule/${action}`;
}

export const scheduleQueryKey = (projectId: string) =>
  ["reportSchedule", projectId] as const;

/** The project's monthly email, if any. Free. */
export function getSchedule(projectId: string) {
  return apiRequest(path(projectId, "get"), stateSchema, "POST", {});
}

/** Creates or replaces the schedule with the design the builder shows now.
 *  Free: nothing is built until the 4th of the month. */
export function saveSchedule(
  projectId: string,
  input: { layout: Layout; recipients: string[]; enabled: boolean },
) {
  return apiRequest(path(projectId, "save"), stateSchema, "POST", input);
}

export function deleteSchedule(projectId: string) {
  return apiRequest(path(projectId, "delete"), stateSchema, "POST", {});
}

const EMAIL = /^[^\s@,;]+@[^\s@,;]+\.[^\s@,;]+$/;

/** Reads "a@x.com, b@y.com" (commas, semicolons or spaces) into the list the
 *  server wants: lower case, no duplicates, at most five, each one valid. */
export function parseRecipients(text: string): {
  emails: string[];
  error: string | null;
} {
  const emails: string[] = [];
  for (const part of text.split(/[\s,;]+/)) {
    const address = part.trim().toLowerCase();
    if (!address) continue;
    if (!EMAIL.test(address)) {
      return { emails, error: `“${part}” is not a valid email address.` };
    }
    if (!emails.includes(address)) emails.push(address);
  }
  if (emails.length > MAX_SCHEDULE_RECIPIENTS) {
    return {
      emails,
      error: `Add up to ${MAX_SCHEDULE_RECIPIENTS} email addresses.`,
    };
  }
  return { emails, error: null };
}

/** "2027-01-04" as "4 Jan 2027", in UTC like the server's dates. */
export function formatScheduleDate(date: string) {
  return new Date(`${date.slice(0, 10)}T00:00:00Z`).toLocaleDateString(
    "en-GB",
    { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" },
  );
}

/** "2026-11" as "November 2026". */
export function formatScheduleMonth(month: string) {
  return new Date(`${month}-01T00:00:00Z`).toLocaleDateString("en-GB", {
    month: "long",
    year: "numeric",
    timeZone: "UTC",
  });
}
