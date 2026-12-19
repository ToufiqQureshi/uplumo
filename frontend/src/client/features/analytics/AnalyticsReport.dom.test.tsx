// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type * as AnalyticsCards from "./AnalyticsCards";
import { AnalyticsPage } from "./AnalyticsPage";
import {
  analyticsSummaryQueryOptions,
  rangeForDays,
  type AnalyticsSummary,
} from "./analyticsApi";

// The report answers the owner's questions in order, on one page, and hides
// a list with nothing in it (owner, 19 Dec 2026: "simple hona chahiye").

vi.mock("@/client/features/projects/ProjectPageHeader", () => ({
  ProjectPageHeader: ({ title }: { title: string }) => <h1>{title}</h1>,
}));
vi.mock("./CountriesCard", () => ({ CountriesCard: () => null }));
vi.mock("./AudienceJourneyCards", () => ({
  ClickDestinationsCard: () => null,
}));
vi.mock("./LeadActionsCard", () => ({
  LEAD_ACTIONS_ID: "lead-actions",
  LeadActionsCard: () => null,
}));
vi.mock("./AnalyticsCards", async (importOriginal) => ({
  ...(await importOriginal<typeof AnalyticsCards>()),
  TrafficChartCard: () => <p>chart</p>,
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;
let summary: AnalyticsSummary;

beforeEach(() => {
  summary = {
    visitors: 120,
    pageviews: 300,
    sessions: 150,
    engagedSessions: 60,
    bounceRate: 0.6,
    totalEngagementMs: 0,
    avgEngagementMs: 0,
    series: [],
    audience: [],
    topPages: [{ path: "/pricing", pageviews: 80, avgEngagementMs: 30_000 }],
    channels: [],
    aiSources: [{ source: "chatgpt", visitors: 12 }],
    referrers: [],
    devices: [{ device: "mobile", visitors: 70 }],
    events: [{ name: "call_click", count: 5, visitors: 4 }],
    campaigns: [],
    entries: [{ path: "/blog/guide", sessions: 90, avgEngagementMs: 45_000 }],
    exits: [],
    acquisitionChannels: [
      { channel: "search", sessions: 100 },
      { channel: "ai", sessions: 50 },
    ],
    previousVisitors: 100,
    leads: {
      configured: false,
      count: 0,
      visitors: 0,
      previousVisitors: 0,
      untiedVisitors: 0,
      actions: [],
      pages: [],
    },
    sourceLeads: [{ channel: "search", visitors: 80, leadVisitors: 0 }],
    aiLandings: [
      { source: "chatgpt", path: "/blog/guide", visitors: 12, leadVisitors: 0 },
    ],
  };
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

async function show() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  });
  client.setQueryData(
    analyticsSummaryQueryOptions("p1", rangeForDays(30, new Date())).queryKey,
    summary,
  );
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <AnalyticsPage projectId="p1" days={30} onDaysChange={() => {}} />
      </QueryClientProvider>,
    );
  });
}

const headings = () =>
  [...host.querySelectorAll("h2")].map((h) => h.textContent);

it("answers how many, where from, why, what and where to, in that order", async () => {
  await show();
  const text = host.textContent ?? "";
  for (const label of ["Visitors", "Visits", "Sent by AI"])
    expect(text).toContain(label);
  expect(text).toContain("+20% (was 100)");
  expect(text).toContain("10% of visitors came from ChatGPT");
  // Leads stay unguessed until the owner picks them.
  expect(text).toContain("Choose lead actions");
  expect(text).toContain(
    "Most visits came from search engines (67%). /blog/guide brought in the most visits (90).",
  );
  const order = [
    "Where they came from",
    "Why they came",
    "What they did",
    "Where they went",
  ].map((h) => headings().indexOf(h));
  expect(
    order.every((at, i) => at >= 0 && (i === 0 || at > order[i - 1])),
  ).toBe(true);
  expect(text).toContain("Pages that brought them in");
  expect(text).toContain("Phone call");
  expect(text).toContain("Their devices");
});

it("hides lists with nothing in them and the old all-numbers drawer", async () => {
  await show();
  const text = host.textContent ?? "";
  expect(text).not.toContain("Websites that sent visitors");
  expect(text).not.toContain("Campaigns (UTM links)");
  expect(text).not.toContain("Last page before leaving");
  expect(text).not.toContain("All numbers");
  expect(text).not.toMatch(/visitor-days|Tab-scoped/i);
  expect(host.querySelector("details")).toBeNull();
});
