/** The widgets a report can hold, grouped by the source of their numbers.
 *  Labels and choices here are what the builder offers; the server checks
 *  every value again (backend/internal/sitereport/layout.go). */
import type { WidgetType } from "./reportLayout";

/** Where a widget's numbers come from. Keys match the backend sections. */
export type SourceId =
  | "search"
  | "traffic"
  | "ai_visibility"
  | "rankings"
  | "more"
  | "content";

/** What a widget lets the user pick by name. */
export type ItemKind = "pages" | "keywords" | "competitors" | "prompts";

type CatalogEntry = {
  type: WidgetType;
  label: string;
  description: string;
  /** A short tag for the kind of drawing: numbers, a chart, a table. */
  shape: "Numbers" | "Line" | "Bars" | "Table" | "Text" | "Section" | "Donut";
  metrics?: { value: string; label: string }[];
  views?: { value: string; label: string }[];
  items?: { kind: ItemKind; label: string; hint: string };
  limit?: boolean;
  text?: "line" | "long";
};

const SEARCH_METRICS = [
  { value: "clicks", label: "Clicks" },
  { value: "impressions", label: "Impressions" },
  { value: "ctr", label: "CTR" },
  { value: "position", label: "Position" },
];
const TABLE_OR_BARS = [
  { value: "table", label: "Table" },
  { value: "bars", label: "Bars" },
];
const BARS_OR_TABLE = [TABLE_OR_BARS[1], TABLE_OR_BARS[0]];
const DONUT_BARS_OR_TABLE = [
  { value: "donut", label: "Donut" },
  ...BARS_OR_TABLE,
];
const PAGES = {
  kind: "pages" as const,
  label: "Pages",
  hint: "Paste a URL or a path such as /pricing",
};

export const SOURCES: {
  id: SourceId;
  label: string;
  description: string;
  /** The backend section whose availability this source reports. */
  section?: string;
  widgets: CatalogEntry[];
}[] = [
  {
    id: "search",
    label: "Google Search Console",
    description: "Clicks, searches, pages",
    section: "search",
    widgets: [
      {
        type: "gsc_kpis",
        label: "Headline numbers",
        description: "Clicks, impressions, CTR and position with change",
        shape: "Numbers",
        metrics: SEARCH_METRICS,
      },
      {
        type: "gsc_trend",
        label: "Trend over time",
        description: "Clicks and impressions per day",
        shape: "Line",
        metrics: SEARCH_METRICS.slice(0, 2),
      },
      {
        type: "gsc_chosen_pages",
        label: "Pages you choose",
        description: "Only the URLs you add, with their change",
        shape: "Table",
        metrics: SEARCH_METRICS,
        views: TABLE_OR_BARS,
        items: PAGES,
      },
      {
        type: "gsc_queries",
        label: "Top searches",
        description: "What people searched to find the site",
        shape: "Table",
        metrics: SEARCH_METRICS,
        views: TABLE_OR_BARS,
        limit: true,
      },
      {
        type: "gsc_pages",
        label: "Top pages",
        description: "Pages Google sent the most clicks to",
        shape: "Table",
        metrics: SEARCH_METRICS,
        views: TABLE_OR_BARS,
        limit: true,
      },
      {
        type: "gsc_opportunities",
        label: "Close to page one",
        description: "Searches just off page one worth pushing",
        shape: "Table",
        limit: true,
      },
      {
        type: "gsc_movers",
        label: "Rising and falling searches",
        description: "Searches that gained or lost the most clicks",
        shape: "Table",
        limit: true,
      },
      {
        type: "gsc_countries",
        label: "Countries",
        description: "Where searchers are",
        shape: "Table",
        metrics: SEARCH_METRICS,
        views: TABLE_OR_BARS,
        limit: true,
      },
    ],
  },
  {
    id: "traffic",
    label: "Google Analytics 4",
    description: "Visitors, sources, pages",
    section: "traffic",
    widgets: [
      {
        type: "ga4_kpis",
        label: "Visitors and visits",
        description: "Visitors, visits, bounce, visit time, key events",
        shape: "Numbers",
        metrics: [
          { value: "totalUsers", label: "Visitors" },
          { value: "newUsers", label: "New visitors" },
          { value: "sessions", label: "Visits" },
          { value: "bounceRate", label: "Bounce rate" },
          { value: "averageSessionDuration", label: "Avg. visit time" },
          { value: "keyEvents", label: "Key events" },
          { value: "screenPageViews", label: "Page views" },
        ],
      },
      {
        type: "ga4_sources_trend",
        label: "Visits per day by source",
        description: "Stacked by channel: shows what caused a spike",
        shape: "Bars",
      },
      {
        type: "ga4_channels",
        label: "Where visitors come from",
        description: "Visits, share and bounce per channel",
        shape: "Donut",
        views: DONUT_BARS_OR_TABLE,
      },
      {
        type: "ga4_chosen_pages",
        label: "Pages you choose",
        description: "Visits, engagement and key events for URLs you add",
        shape: "Table",
        metrics: [
          { value: "sessions", label: "Visits" },
          { value: "totalUsers", label: "Visitors" },
          { value: "bounceRate", label: "Bounce rate" },
          { value: "averageSessionDuration", label: "Avg. visit time" },
          { value: "keyEvents", label: "Key events" },
        ],
        views: TABLE_OR_BARS,
        items: PAGES,
      },
      {
        type: "ga4_landing_pages",
        label: "Landing pages",
        description: "Where visits start, with bounce and visit time",
        shape: "Table",
        metrics: [
          { value: "sessions", label: "Visits" },
          { value: "bounceRate", label: "Bounce rate" },
          { value: "averageSessionDuration", label: "Avg. visit time" },
          { value: "keyEvents", label: "Key events" },
        ],
        views: TABLE_OR_BARS,
        limit: true,
      },
      {
        type: "ga4_audience",
        label: "New vs returning",
        description: "Who came back, and how engaged they were",
        shape: "Table",
      },
    ],
  },
  {
    id: "ai_visibility",
    label: "AI visibility",
    description: "ChatGPT, Gemini and more",
    section: "ai_visibility",
    widgets: [
      {
        type: "ai_summary",
        label: "Mentioned and cited",
        description:
          "Share of answers that name or cite the brand, vs the last check",
        shape: "Numbers",
      },
      {
        type: "ai_rivals",
        label: "Who AI cites instead",
        description: "Websites in the answers that are not the client's",
        shape: "Bars",
        views: BARS_OR_TABLE,
        limit: true,
      },
      {
        type: "ai_prompts",
        label: "Prompts you choose",
        description:
          "Per prompt and engine: cited, mentioned or not, and who instead",
        shape: "Table",
        items: {
          kind: "prompts",
          label: "Prompts",
          hint: "Pick from the tracked prompts",
        },
        limit: true,
      },
      {
        type: "ai_engines",
        label: "By AI engine",
        description: "Mentions and citations per engine",
        shape: "Table",
      },
    ],
  },
  {
    id: "rankings",
    label: "Rankings & competitors",
    description: "Positions and search volume",
    section: "rankings",
    widgets: [
      {
        type: "rank_competitors",
        label: "You vs competitors",
        description:
          "Your position next to each competitor, with monthly searches",
        shape: "Table",
        items: {
          kind: "competitors",
          label: "Competitors",
          hint: "Pick domains seen in your rank checks",
        },
        limit: true,
      },
      {
        type: "rank_keywords",
        label: "Keywords you choose",
        description: "Position, change, monthly searches, ranking page",
        shape: "Table",
        items: {
          kind: "keywords",
          label: "Keywords",
          hint: "Leave empty to show every tracked keyword",
        },
        limit: true,
      },
      {
        type: "rank_groups",
        label: "Where keywords rank",
        description: "How many sit in the top 3, 10, 20",
        shape: "Bars",
        views: BARS_OR_TABLE,
      },
      {
        type: "rank_movers",
        label: "Biggest moves",
        description: "Keywords that rose or fell most",
        shape: "Table",
        limit: true,
      },
    ],
  },
  {
    id: "more",
    label: "More data",
    description: "Analytics, local, audit, links",
    widgets: [
      {
        type: "site_analytics",
        label: "Uplumo Analytics",
        description: "Visitors, entry pages, AI referrals and tracked actions",
        shape: "Section",
      },
      {
        type: "local",
        label: "Local visibility",
        description: "Google Maps position, rank grid and reviews",
        shape: "Section",
      },
      {
        type: "audit",
        label: "Site health",
        description: "Audit issues, speed and quality scores",
        shape: "Section",
      },
      {
        type: "backlinks",
        label: "Backlinks",
        description: "Linking websites gained and lost",
        shape: "Section",
      },
    ],
  },
  {
    id: "content",
    label: "Summary and notes",
    description: "What happened, wins, your notes and headings",
    widgets: [
      {
        type: "summary",
        label: "What happened",
        description: "Plain-language lines from the numbers in this report",
        shape: "Text",
      },
      {
        type: "wins",
        label: "Wins this period",
        description:
          "What improved, from the numbers: keywords in the top 10, new links, fixed issues, biggest click gains. Left out when there is none",
        shape: "Text",
      },
      {
        type: "goals",
        label: "Goals",
        description:
          "Progress towards targets you set for the period, such as 1,200 clicks or 20 leads",
        shape: "Numbers",
      },
      {
        type: "text",
        label: "Your note",
        description: "Work done, next steps, anything for the client",
        shape: "Text",
        text: "long",
      },
      {
        type: "heading",
        label: "Section heading",
        description: "Split a page into parts",
        shape: "Text",
        text: "line",
      },
    ],
  },
];

const BY_TYPE = new Map(
  SOURCES.flatMap((source) =>
    source.widgets.map((entry) => [entry.type, { ...entry, source }] as const),
  ),
);

export function catalogEntry(type: WidgetType) {
  const entry = BY_TYPE.get(type);
  if (!entry) throw new Error(`Unknown widget type ${type}`);
  return entry;
}
