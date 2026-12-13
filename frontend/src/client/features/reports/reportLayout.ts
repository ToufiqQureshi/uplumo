/** The report the user builds: pages of widgets and a theme. The shape
 *  matches backend/internal/sitereport/layout.go. */

import { catalogEntry } from "./widgetCatalog";

export const WIDGET_TYPES = [
  "heading",
  "text",
  "summary",
  "wins",
  "goals",
  "gsc_kpis",
  "gsc_trend",
  "gsc_queries",
  "gsc_pages",
  "gsc_chosen_pages",
  "gsc_opportunities",
  "gsc_movers",
  "gsc_countries",
  "ga4_kpis",
  "ga4_sources_trend",
  "ga4_channels",
  "ga4_landing_pages",
  "ga4_chosen_pages",
  "ga4_audience",
  "ai_summary",
  "ai_rivals",
  "ai_prompts",
  "ai_engines",
  "rank_competitors",
  "rank_keywords",
  "rank_groups",
  "rank_movers",
  "site_analytics",
  "local",
  "audit",
  "backlinks",
] as const;

export type WidgetType = (typeof WIDGET_TYPES)[number];

/** Tones a summary line can take, as the report draws them. */
export const LINE_TONES = ["up", "down", "flat", "warn"] as const;
export type LineTone = (typeof LINE_TONES)[number];

/** One line of a summary or wins widget, in the author's words. */
export type EditedLine = { tone: LineTone; title: string; detail?: string };
export type EditedGroup = { title: string; lines: EditedLine[] };

export type WidgetOptions = {
  metrics?: string[];
  items?: string[];
  limit?: number;
  view?: string;
  text?: string;
  /** The author's comment, shown to the client under the widget. */
  note?: string;
  /** Summary and wins only: show `lines` instead of the words the report
   *  writes from the numbers. */
  edited?: boolean;
  lines?: EditedGroup[];
  /** Goals widget only: targets for the period. */
  goals?: Goal[];
};

/** A target for one headline number, such as 1,200 clicks from Google. */
export type Goal = { metric: string; target: number };

/** The numbers a goal can track; the server checks the same list
 *  (goalMetrics in backend/internal/sitereport/layout.go). */
export const GOAL_METRICS = [
  { value: "clicks", label: "Clicks from Google" },
  { value: "impressions", label: "Impressions in Google" },
  { value: "visitors", label: "Website visitors" },
  { value: "sessions", label: "Visits" },
  { value: "keyEvents", label: "Key events" },
  { value: "leads", label: "Visitors who took a lead action" },
  { value: "top10", label: "Keywords in the top 10" },
] as const;
export const MAX_GOALS = 8;

/** A dated note pinned on every daily chart. */
export type ChartNote = { date: string; text: string };

export type Widget = {
  id: string;
  type: WidgetType;
  title?: string;
  width?: "full" | "half";
  options: WidgetOptions;
};

export type LayoutPage = {
  id: string;
  title: string;
  widgets: Widget[];
  /** Replaces the sentence under the page title; "" hides it. */
  intro?: string;
};

export type Theme = {
  accent: string;
  font: "sans" | "serif" | "system" | "mono";
  cover: "simple" | "color" | "presentation";
  showChanges: boolean;
};

export type Layout = {
  theme: Theme;
  pages: LayoutPage[];
  /** Report-wide notes on the daily charts. */
  notes?: ChartNote[];
};

/** The layout as the server takes it: notes still being typed (no date or
 *  no text) and goals without a target are left out until they are whole. */
export function readyLayout(layout: Layout): Layout {
  const notes = (layout.notes ?? []).filter((n) => n.date && n.text.trim());
  return {
    ...layout,
    notes: notes.length > 0 ? notes : undefined,
    pages: layout.pages.map((p) => ({
      ...p,
      widgets: p.widgets.map((w) =>
        w.options.goals
          ? {
              ...w,
              options: {
                ...w.options,
                goals: w.options.goals.filter(
                  (g) => Number.isFinite(g.target) && g.target > 0,
                ),
              },
            }
          : w,
      ),
    })),
  };
}

export const FONTS: { value: Theme["font"]; label: string }[] = [
  { value: "sans", label: "Modern sans" },
  { value: "serif", label: "Classic serif" },
  { value: "system", label: "System" },
  { value: "mono", label: "Monospace" },
];

export const SWATCHES = [
  "#5b3df5",
  "#0b6bcb",
  "#0f766e",
  "#65a30d",
  "#c2410c",
  "#be185d",
  "#141413",
];

export const MAX_PAGES = 12;
export const MAX_WIDGETS = 60;
export const MAX_ITEMS = 20;

export function newId(prefix: string) {
  return `${prefix}-${crypto.randomUUID().slice(0, 8)}`;
}

/** A widget with the catalog's defaults: every metric on, first view. */
/** Rows a new table widget lists: the most the server keeps per table. */
const DEFAULT_TABLE_ROWS = 25;

export function newWidget(type: WidgetType, text = ""): Widget {
  const entry = catalogEntry(type);
  const options: WidgetOptions = {};
  if (entry.metrics) options.metrics = entry.metrics.map((m) => m.value);
  if (entry.views) options.view = entry.views[0].value;
  if (entry.limit) options.limit = DEFAULT_TABLE_ROWS;
  if (entry.items) options.items = [];
  if (entry.text) options.text = text || entry.label;
  if (type === "goals") options.goals = [];
  return { id: newId("w"), type, width: "full", options };
}

function page(title: string, widgets: Widget[]): LayoutPage {
  return { id: newId("p"), title, widgets };
}

function half(widget: Widget): Widget {
  return { ...widget, width: "half" };
}

/** The starting report: every source in full detail, in the order a client
 *  reads it: what happened, AI answers, rivals, then the detail. Widgets whose source
 *  has no data are left out of the client's copy, so one layout fits every
 *  client. */
export function defaultLayout(accent = "#bf9954"): Layout {
  return {
    theme: { accent, font: "sans", cover: "presentation", showChanges: true },
    pages: [
      page("Summary", [
        half(newWidget("summary")),
        half(newWidget("wins")),
        newWidget("text", "What we worked on this month, and what comes next."),
      ]),
      page("AI visibility", [
        newWidget("ai_summary"),
        half(newWidget("ai_rivals")),
        half(newWidget("ai_engines")),
        newWidget("ai_prompts"),
      ]),
      page("Rankings vs competitors", [
        newWidget("rank_competitors"),
        half(newWidget("rank_groups")),
        half(newWidget("rank_movers")),
        newWidget("rank_keywords"),
      ]),
      page("Google Search", [
        newWidget("gsc_kpis"),
        newWidget("gsc_trend"),
        half(newWidget("gsc_queries")),
        half(newWidget("gsc_movers")),
        newWidget("gsc_pages"),
        newWidget("gsc_opportunities"),
        newWidget("gsc_countries"),
      ]),
      page("Website traffic", [
        newWidget("ga4_kpis"),
        newWidget("ga4_sources_trend"),
        half(newWidget("ga4_channels")),
        half(newWidget("ga4_audience")),
        newWidget("ga4_landing_pages"),
      ]),
      page("Uplumo Analytics", [newWidget("site_analytics")]),
      page("Local visibility", [newWidget("local")]),
      page("Site health and links", [
        newWidget("audit"),
        newWidget("backlinks"),
      ]),
    ],
  };
}

export function widgetCount(layout: Layout) {
  return layout.pages.reduce((sum, p) => sum + p.widgets.length, 0);
}

/** Moves an item from one index to another, as dnd-kit reports it. */
export function move<T>(list: T[], from: number, to: number): T[] {
  if (
    from === to ||
    from < 0 ||
    to < 0 ||
    from >= list.length ||
    to >= list.length
  )
    return list;
  const next = [...list];
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item);
  return next;
}

export function updateWidget(
  layout: Layout,
  id: string,
  change: (w: Widget) => Widget,
): Layout {
  return {
    ...layout,
    pages: layout.pages.map((p) => ({
      ...p,
      widgets: p.widgets.map((w) => (w.id === id ? change(w) : w)),
    })),
  };
}

export function removeWidget(layout: Layout, id: string): Layout {
  return {
    ...layout,
    pages: layout.pages.map((p) => ({
      ...p,
      widgets: p.widgets.filter((w) => w.id !== id),
    })),
  };
}

export function duplicateWidget(layout: Layout, id: string): Layout {
  return {
    ...layout,
    pages: layout.pages.map((p) => {
      const index = p.widgets.findIndex((w) => w.id === id);
      if (index < 0) return p;
      const copy = { ...p.widgets[index], id: newId("w") };
      return {
        ...p,
        widgets: [
          ...p.widgets.slice(0, index + 1),
          copy,
          ...p.widgets.slice(index + 1),
        ],
      };
    }),
  };
}

export function findWidget(layout: Layout, id: string | null) {
  for (const p of layout.pages) {
    const widget = p.widgets.find((w) => w.id === id);
    if (widget) return { page: p, widget };
  }
  return null;
}
