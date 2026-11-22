import type { Ga4Field } from "./ga4Api";

/** How a metric's numbers read: Google's metric type, plus the GA4 naming
 *  rule that every `...Rate` metric is a 0-1 fraction. */
type MetricKind = "count" | "percent" | "seconds" | "currency" | "decimal";

export function metricKind(name: string, type?: string): MetricKind {
  if (name.endsWith("Rate")) return "percent";
  switch (type) {
    case "TYPE_INTEGER":
      return "count";
    case "TYPE_SECONDS":
    case "TYPE_MILLISECONDS":
    case "TYPE_MINUTES":
    case "TYPE_HOURS":
      return "seconds";
    case "TYPE_CURRENCY":
      return "currency";
    default:
      return "decimal";
  }
}

const UNIT_SECONDS: Record<string, number> = {
  TYPE_MILLISECONDS: 0.001,
  TYPE_MINUTES: 60,
  TYPE_HOURS: 3600,
};

/** Counts and money can be added up across rows, so a row's share of the
 *  total means something. Averages, rates and per-user numbers cannot. */
export function isAdditive(name: string, type?: string): boolean {
  const kind = metricKind(name, type);
  return (
    (kind === "count" || kind === "currency") &&
    !/^average|PerUser$|PerSession$|PerActiveUser$/.test(name)
  );
}

/** Metrics where a higher number is bad news. Every other metric is read
 *  the usual way: up is good. */
const LOWER_IS_BETTER = new Set(["bounceRate"]);
export function lowerIsBetter(name: string): boolean {
  return LOWER_IS_BETTER.has(name);
}

/** Metrics where higher means visitors stayed and engaged; used to find
 *  rows that do worse than the site. */
const QUALITY_METRICS = new Set([
  "bounceRate",
  "engagementRate",
  "averageSessionDuration",
  "sessionKeyEventRate",
  "userKeyEventRate",
]);
export function isQualityMetric(name: string): boolean {
  return QUALITY_METRICS.has(name);
}

const countFormat = new Intl.NumberFormat(undefined, {
  maximumFractionDigits: 0,
});
const decimalFormat = new Intl.NumberFormat(undefined, {
  maximumFractionDigits: 2,
});

export function formatDuration(seconds: number): string {
  const total = Math.round(seconds);
  if (total < 60) return `${total}s`;
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const rest = total % 60;
  return hours > 0 ? `${hours}h ${minutes}m` : `${minutes}m ${rest}s`;
}

export function formatMetric(
  value: number | null | undefined,
  name: string,
  type: string | undefined,
  currency: string,
): string {
  if (value === null || value === undefined) return "—";
  switch (metricKind(name, type)) {
    case "count":
      return countFormat.format(value);
    case "percent":
      return `${(value * 100).toFixed(1)}%`;
    case "seconds":
      return formatDuration(value * (UNIT_SECONDS[type ?? ""] ?? 1));
    case "currency":
      try {
        return new Intl.NumberFormat(undefined, {
          style: "currency",
          currency,
          maximumFractionDigits: 2,
        }).format(value);
      } catch {
        return decimalFormat.format(value);
      }
    case "decimal":
      return decimalFormat.format(value);
  }
}

/** GA4 `date` comes as YYYYMMDD; every other value is shown as Google sent it. */
export function formatDimension(name: string, value: string): string {
  if (name === "date" && /^\d{8}$/.test(value)) {
    return new Date(
      `${value.slice(0, 4)}-${value.slice(4, 6)}-${value.slice(6, 8)}T00:00:00Z`,
    ).toLocaleDateString(undefined, {
      month: "short",
      day: "numeric",
      year: "numeric",
      timeZone: "UTC",
    });
  }
  return value === "" ? "(empty)" : value;
}

export function fieldLabel(fields: Ga4Field[] | undefined, name: string) {
  return fields?.find((field) => field.apiName === name)?.uiName ?? name;
}

export function fieldType(fields: Ga4Field[] | undefined, name: string) {
  return fields?.find((field) => field.apiName === name)?.type;
}

/** Ready-made reports for the "What do you want to see?" dropdown. Every one
 *  can be changed afterwards with the dimension and metric pickers. */
export const GA4_PRESETS = [
  {
    id: "channels",
    label: "Where visitors come from",
    dimensions: ["sessionDefaultChannelGroup"],
    metrics: [
      "totalUsers",
      "newUsers",
      "sessions",
      "bounceRate",
      "engagementRate",
      "keyEvents",
    ],
  },
  {
    id: "source",
    label: "Source / medium",
    dimensions: ["sessionSourceMedium"],
    metrics: [
      "totalUsers",
      "sessions",
      "bounceRate",
      "engagementRate",
      "keyEvents",
    ],
  },
  {
    id: "landing",
    label: "Landing pages (first page seen)",
    dimensions: ["landingPage"],
    metrics: [
      "sessions",
      "totalUsers",
      "bounceRate",
      "averageSessionDuration",
      "keyEvents",
    ],
  },
  {
    id: "pages",
    label: "All pages",
    dimensions: ["pagePath"],
    metrics: [
      "screenPageViews",
      "activeUsers",
      "bounceRate",
      "engagementRate",
      "keyEvents",
    ],
  },
  {
    id: "countries",
    label: "Countries",
    dimensions: ["country"],
    metrics: [
      "activeUsers",
      "newUsers",
      "sessions",
      "engagementRate",
      "keyEvents",
    ],
  },
  {
    id: "cities",
    label: "Cities",
    dimensions: ["city"],
    metrics: ["activeUsers", "sessions", "engagementRate", "keyEvents"],
  },
  {
    id: "devices",
    label: "Devices",
    dimensions: ["deviceCategory"],
    metrics: [
      "activeUsers",
      "sessions",
      "bounceRate",
      "engagementRate",
      "keyEvents",
    ],
  },
  {
    id: "browsers",
    label: "Browsers",
    dimensions: ["browser"],
    metrics: ["activeUsers", "sessions", "bounceRate", "engagementRate"],
  },
  {
    id: "returning",
    label: "New vs returning visitors",
    dimensions: ["newVsReturning"],
    metrics: [
      "activeUsers",
      "sessions",
      "engagementRate",
      "averageSessionDuration",
      "keyEvents",
    ],
  },
  {
    id: "events",
    label: "Events and key events",
    dimensions: ["eventName"],
    metrics: ["eventCount", "totalUsers", "keyEvents"],
  },
  {
    id: "campaigns",
    label: "Campaigns",
    dimensions: ["sessionCampaignName"],
    metrics: ["sessions", "totalUsers", "engagementRate", "keyEvents"],
  },
  {
    id: "products",
    label: "Products (ecommerce)",
    dimensions: ["itemName"],
    metrics: [
      "itemsViewed",
      "itemsAddedToCart",
      "itemsPurchased",
      "itemRevenue",
    ],
  },
  {
    id: "search",
    label: "Site search terms",
    dimensions: ["searchTerm"],
    metrics: ["eventCount", "totalUsers"],
  },
  {
    id: "daily",
    label: "Day by day",
    dimensions: ["date"],
    metrics: ["activeUsers", "newUsers", "sessions", "bounceRate", "keyEvents"],
  },
] as const satisfies readonly {
  id: string;
  label: string;
  dimensions: readonly string[];
  metrics: readonly string[];
}[];
