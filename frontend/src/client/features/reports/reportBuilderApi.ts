import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";
import { WIDGET_TYPES, type Layout } from "./reportLayout";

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

const previewSchema = z.object({
  html: z.string(),
  skipped: skippedSchema,
  period: z.object({ label: z.string(), compare: z.string() }),
});

/** Renders the report with real data. Free: Google reads are not billed and
 *  every other source is stored data; the server reuses reads for 5 minutes. */
export function previewReport(
  projectId: string,
  input: PeriodInput & { title: string; layout: Layout },
) {
  return apiRequest(path(projectId, "preview"), previewSchema, "POST", input);
}

const resultSchema = z.object({
  reportId: z.string(),
  title: z.string(),
  shareToken: z.string().nullable(),
  skipped: skippedSchema,
});

/** Saves the report (and a client link when asked). 0 credits. */
export function generateReport(
  projectId: string,
  input: PeriodInput & { title: string; layout: Layout; share: boolean },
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
  }),
});
const layoutSchema = z.object({
  theme: z.object({
    accent: z.string(),
    font: z.enum(["sans", "serif", "system", "mono"]),
    cover: z.enum(["simple", "color"]),
    showChanges: z.boolean(),
  }),
  pages: z.array(
    z.object({
      id: z.string(),
      title: z.string(),
      widgets: z.array(widgetSchema),
    }),
  ),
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
