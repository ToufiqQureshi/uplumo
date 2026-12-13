import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";
import { LINE_TONES, WIDGET_TYPES, type Layout } from "./reportLayout";

/** The report period: a rolling window or exact dates. */
type PeriodInput = (
  | { periodDays: 7 | 28 | 90 }
  | { startDate: string; endDate: string }
) & {
  /** The earlier window to compare with; the server defaults to "previous". */
  compare?: "previous" | "month" | "year" | "custom";
  /** Both required with compare "custom", forbidden otherwise. */
  compareStartDate?: string;
  compareEndDate?: string;
};

function path(projectId: string, action: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/reports/${action}`;
}

const skippedSchema = z.array(
  z.object({ widgetId: z.string(), section: z.string(), reason: z.string() }),
);

const editedGroupSchema = z.object({
  title: z.string(),
  lines: z.array(
    z.object({
      tone: z.enum(LINE_TONES),
      title: z.string(),
      detail: z.string().optional(),
    }),
  ),
});

const contentSchema = z.object({
  fields: z.array(
    z.object({
      id: z.string(),
      pageId: z.string().optional(),
      widgetId: z.string().optional(),
      label: z.string(),
      kind: z.enum(["text", "url", "number"]),
      value: z.string(),
      max: z.number().optional(),
    }),
  ),
  missing: z.array(z.string()),
});
export type ReportContent = z.infer<typeof contentSchema>;
export type ContentEdits = Record<string, string>;

const previewSchema = z.object({
  html: z.string(),
  skipped: skippedSchema,
  period: z.object({ label: z.string(), compare: z.string() }),
  /** The words the report writes from the numbers, to start an edit from. */
  text: z.object({
    widgets: z.record(z.string(), z.array(editedGroupSchema)),
    pages: z.record(z.string(), z.string()),
  }),
  content: contentSchema.optional(),
});
export type AutoText = z.infer<typeof previewSchema>["text"];

/** Renders the report with real data. Free: Google reads are not billed and
 *  every other source is stored data; the server reuses reads for 30 minutes
 *  (2 minutes for "not connected" or "nothing saved yet"). */
export function previewReport(
  projectId: string,
  input: PeriodInput & {
    title: string;
    layout: Layout;
    editContent?: boolean;
    contentEdits?: ContentEdits;
  },
) {
  return apiRequest(path(projectId, "preview"), previewSchema, "POST", input);
}

const resultSchema = z.object({
  reportId: z.string(),
  title: z.string(),
  shareToken: z.string().nullable(),
  skipped: skippedSchema,
});

/** Saves the report (and a client link when asked). With reportId it
 *  updates that report and keeps its client link. 0 credits. */
export function generateReport(
  projectId: string,
  input: PeriodInput & {
    title: string;
    layout: Layout;
    share: boolean;
    reportId?: string;
    contentEdits?: ContentEdits;
  },
) {
  return apiRequest(path(projectId, "generate"), resultSchema, "POST", input);
}

const optionsSchema = z.object({
  sources: z.record(z.string(), z.string()),
  pages: z.array(z.string()),
  keywords: z.array(z.string()),
  competitors: z.array(z.string()),
  prompts: z.array(z.string()),
});
export type ReportOptions = z.infer<typeof optionsSchema>;

/** What this project's data can fill: source status and items to pick. */
export function getReportOptions(projectId: string, period: PeriodInput) {
  return apiRequest(path(projectId, "options"), optionsSchema, "POST", period);
}

const widgetSchema = z.object({
  id: z.string(),
  type: z.enum(WIDGET_TYPES),
  title: z.string().optional(),
  width: z.enum(["full", "half"]).optional(),
  options: z.object({
    metrics: z.array(z.string()).optional(),
    items: z.array(z.string()).optional(),
    limit: z.number().optional(),
    view: z.string().optional(),
    text: z.string().optional(),
    note: z.string().optional(),
    edited: z.boolean().optional(),
    lines: z.array(editedGroupSchema).optional(),
    goals: z
      .array(z.object({ metric: z.string(), target: z.number() }))
      .optional(),
  }),
});
const layoutSchema = z.object({
  theme: z.object({
    accent: z.string(),
    font: z.enum(["sans", "serif", "system", "mono"]),
    cover: z.enum(["simple", "color", "presentation"]),
    showChanges: z.boolean(),
  }),
  pages: z.array(
    z.object({
      id: z.string(),
      title: z.string(),
      widgets: z.array(widgetSchema),
      intro: z.string().optional(),
    }),
  ),
  notes: z.array(z.object({ date: z.string(), text: z.string() })).optional(),
});
const savedLayoutSchema = z.object({
  id: z.string(),
  name: z.string(),
  layout: layoutSchema,
  updatedAt: z.string(),
});

export const layoutsQueryKey = (projectId: string) =>
  ["reportLayouts", projectId] as const;

export async function listLayouts(projectId: string) {
  const out = await apiRequest(
    path(projectId, "layouts/list"),
    z.object({ layouts: z.array(savedLayoutSchema) }),
    "POST",
    {},
  );
  return out.layouts;
}

export function saveLayout(
  projectId: string,
  input: { id?: string; name: string; layout: Layout },
) {
  return apiRequest(
    path(projectId, "layouts/save"),
    savedLayoutSchema,
    "POST",
    input,
  );
}

export function deleteLayout(projectId: string, id: string) {
  return apiRequest(
    path(projectId, "layouts/delete"),
    z.object({ id: z.string() }),
    "POST",
    { id },
  );
}

const savedInputSchema = z.object({
  title: z.string(),
  periodDays: z.number(),
  startDate: z.string().optional(),
  endDate: z.string().optional(),
  compare: z.enum(["previous", "month", "year", "custom"]).optional(),
  compareStartDate: z.string().optional(),
  compareEndDate: z.string().optional(),
  layout: layoutSchema,
  reportId: z.string(),
  contentEdits: z.record(z.string(), z.string()).optional(),
});

/** What a saved report was built from, to open it in the builder again.
 *  Reads one stored row; no provider call. */
export async function loadReport(projectId: string, reportId: string) {
  const out = await apiRequest(
    path(projectId, "load"),
    z.object({ input: savedInputSchema }),
    "POST",
    { reportId },
  );
  return out.input;
}
