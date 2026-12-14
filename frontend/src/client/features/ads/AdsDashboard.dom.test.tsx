// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { AdsDashboard } from "./AdsDashboard";

const campaign = {
  id: "sample-draft",
  provider: "google",
  providerId: "123",
  state: "paused",
  draft: {
    name: "Search pilot",
    landingPage: "https://example.invalid/contact",
    locationId: "2840",
    languageId: "1000",
    conversionAction: "customers/1234567890/conversionActions/456",
    keywords: ["accounting service"],
    headlines: ["Local accounting", "Get a quote", "Book a call"],
    descriptions: ["Talk to an accountant.", "Choose a time that works."],
    politicalDeclaration: true,
    budgetMicros: 140_000_000,
    maxCpcMicros: 1_000_000,
    start: "2030-01-01 00:00:00",
    end: "2030-01-14 00:00:00",
  },
};

const tiers = [
  ["ads_starter_30", "Uplumo Ads Starter (30 days)", 1499, 29, 25000, 500, 1],
  ["ads_growth_30", "Uplumo Ads Growth (30 days)", 4999, 99, 100000, 2000, 3],
  ["ads_scale_30", "Uplumo Ads Scale (30 days)", 14999, 299, 500000, 10000, 10],
].map(([id, name, priceInr, priceUsd, adSpendInr, adSpendUsd, adAccounts]) => ({
  id,
  name,
  priceInr,
  priceUsd,
  adsDays: 30,
  adSpendInr,
  adSpendUsd,
  adAccounts,
}));

const account = {
  id: "1234567890",
  descriptiveName: "Pilot account",
  currencyCode: "USD",
  timeZone: "UTC",
  testAccount: true,
  provider: "google",
};

const activeAddon = {
  active: true,
  unlimited: false,
  packId: "ads_starter_30",
  name: "Uplumo Ads Starter (30 days)",
  periodStart: "2030-01-01T00:00:00Z",
  activeUntil: new Date(Date.now() + 12 * 86_400_000).toISOString(),
  tiers,
  canBuy: true,
  currency: "USD",
  spend: { usedMicros: 300_000_000, limitMicros: 500_000_000 },
  accountsUsed: 1,
  accountsLimit: 1,
  opsLeftToday: 250,
  opsLimitPerDay: 300,
};

let root: Root;
let host: HTMLDivElement;
let client: QueryClient;

beforeEach(() => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(async () => {
  await act(async () => root.unmount());
  client.clear();
  host.remove();
  vi.unstubAllGlobals();
});

function dashboardBody(overrides: object = {}) {
  return {
    configured: true,
    canManage: true,
    canConnect: true,
    projectName: "Example Co",
    account,
    addon: activeAddon,
    campaigns: [campaign],
    grants: [],
    ...overrides,
  };
}

async function open(
  answer: (url: string, request?: RequestInit) => Response | Promise<Response>,
) {
  const fetcher = vi.fn(async (url: string, request?: RequestInit) =>
    answer(url, request),
  );
  vi.stubGlobal("fetch", fetcher);
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <AdsDashboard projectId="example-project" />
      </QueryClientProvider>,
    );
  });
  return fetcher;
}

const button = (text: string) =>
  Array.from(host.querySelectorAll("button")).find((item) =>
    item.textContent?.includes(text),
  );

it("keeps ads paused until the operator approves the exact displayed budget and account", async () => {
  const fetcher = await open((url, request) => {
    if (url.endsWith("/launch") && request?.method === "POST")
      return Response.json({ ok: true });
    if (url.endsWith("/summary")) return Response.json({}, { status: 404 });
    return Response.json(dashboardBody());
  });
  await vi.waitFor(() => expect(host.textContent).toContain("Launch campaign"));
  const launch = button("Launch campaign");
  const checkbox = host.querySelector<HTMLInputElement>(
    'input[type="checkbox"]',
  );
  expect(launch?.disabled).toBe(true);
  expect(
    fetcher.mock.calls.some(([, request]) => request?.method === "POST"),
  ).toBe(false);
  expect(host.textContent).toContain("$140.00");
  expect(host.textContent).toContain("Google bills your Google Ads account");

  await act(async () => checkbox?.click());
  expect(launch?.disabled).toBe(false);
  await act(async () => launch?.click());
  const launches = fetcher.mock.calls.filter(([url]) =>
    url.endsWith("/launch"),
  );
  expect(launches).toHaveLength(1);
  const body = launches[0]?.[1]?.body;
  expect(typeof body === "string" && JSON.parse(body)).toEqual({
    customer: "1234567890",
    currency: "USD",
    budgetMicros: 140_000_000,
  });
});

it("shows the tier, limits and the project in the top bar and add-on card", async () => {
  await open((url) =>
    url.endsWith("/summary")
      ? Response.json({}, { status: 404 })
      : Response.json(dashboardBody()),
  );
  await vi.waitFor(() => expect(host.textContent).toContain("Example Co"));
  expect(host.textContent).toContain("Starter");
  expect(host.textContent).toMatch(/12 days left/);
  expect(host.textContent).toContain("$300.00 of $500.00");
  expect(host.textContent).toContain("1 of 1");
  expect(host.textContent).toContain("250 of 300");
  expect(host.textContent).toContain("In review / paused");
  expect(host.querySelector('img[src="/logo.svg"]')).not.toBeNull();
});

it("offers the three tiers without the add-on and never asks Google on load", async () => {
  const fetcher = await open(() =>
    Response.json(
      dashboardBody({
        account: null,
        campaigns: [],
        addon: {
          ...activeAddon,
          active: false,
          packId: undefined,
          name: undefined,
          activeUntil: null,
          spend: null,
          currency: "INR",
        },
      }),
    ),
  );
  await vi.waitFor(() => expect(host.textContent).toContain("Get Uplumo Ads"));
  expect(host.textContent).toContain("₹1,499");
  expect(host.textContent).toContain("₹4,999");
  expect(host.textContent).toContain("₹14,999");
  expect(host.textContent).toContain("No add-on");
  expect(host.textContent).not.toContain("New campaign");
  expect(host.querySelector("#ads-connect")).toBeNull();
  expect(host.querySelectorAll('a[href$="/billing#ads-addon"]')).toHaveLength(
    3,
  );
  expect(fetcher.mock.calls).toHaveLength(1);
  expect(fetcher.mock.calls[0]?.[1]?.method).toBeUndefined();
});

it("shows dollar prices with tax noted outside India", async () => {
  await open(() =>
    Response.json(
      dashboardBody({
        account: null,
        campaigns: [],
        addon: {
          ...activeAddon,
          active: false,
          activeUntil: null,
          spend: null,
        },
      }),
    ),
  );
  await vi.waitFor(() => expect(host.textContent).toContain("$29"));
  expect(host.textContent).toContain("+ tax");
});

it("asks a paid plan to buy and a free plan to upgrade", async () => {
  await open(() =>
    Response.json(
      dashboardBody({
        account: null,
        campaigns: [],
        addon: { ...activeAddon, active: false, canBuy: false, spend: null },
      }),
    ),
  );
  await vi.waitFor(() =>
    expect(host.textContent).toContain("add-on for paid plans"),
  );
  expect(host.textContent).not.toContain("Buy on Billing");
});

it("explains a refused launch when the add-on has ended and links to the tiers", async () => {
  await open((url, request) => {
    if (url.endsWith("/launch") && request?.method === "POST")
      return Response.json(
        {
          error: {
            code: "ads_addon_required",
            message: "Uplumo Ads is an add-on. Buy a tier.",
          },
        },
        { status: 402 },
      );
    if (url.endsWith("/summary")) return Response.json({}, { status: 404 });
    return Response.json(dashboardBody());
  });
  await vi.waitFor(() => expect(host.textContent).toContain("Launch campaign"));
  await act(async () =>
    host.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click(),
  );
  await act(async () => button("Launch campaign")?.click());
  await vi.waitFor(() => expect(host.textContent).toContain("Buy a tier."));
  expect(host.textContent).toContain("See Uplumo Ads tiers");
});

it("tells the customer the daily Google limit is reached", async () => {
  await open((url, request) => {
    if (url.endsWith("/pause") && request?.method === "POST")
      return Response.json(
        {
          error: {
            code: "ads_quota",
            message:
              "Daily Google Ads limit reached for this workspace; resets at 00:00 UTC.",
          },
        },
        { status: 429 },
      );
    if (url.endsWith("/summary")) return Response.json({}, { status: 404 });
    return Response.json(
      dashboardBody({ campaigns: [{ ...campaign, state: "enabled" }] }),
    );
  });
  await vi.waitFor(() => expect(host.textContent).toContain("Pause campaign"));
  await act(async () => button("Pause campaign")?.click());
  await vi.waitFor(() =>
    expect(host.textContent).toContain("Daily Google Ads limit reached"),
  );
});

it("offers sign-in again when the Google grant expired", async () => {
  await open((url, request) => {
    if (url.endsWith("/sync") && request?.method === "POST")
      return Response.json(
        {
          error: {
            code: "ads_grant_unavailable",
            message: "Connect your Google Ads access again.",
          },
        },
        { status: 409 },
      );
    if (url.endsWith("/summary")) return Response.json({}, { status: 404 });
    return Response.json(dashboardBody());
  });
  await vi.waitFor(() =>
    expect(host.textContent).toContain("Sync from Google"),
  );
  await act(async () => button("Sync from Google")?.click());
  await vi.waitFor(() =>
    expect(host.textContent).toContain("Connect your Google Ads access again."),
  );
  expect(button("Sign in to Google again")).toBeDefined();
});

it("marks an uncertain campaign and offers Verify with Google", async () => {
  await open((url) =>
    url.endsWith("/summary")
      ? Response.json({}, { status: 404 })
      : Response.json(
          dashboardBody({ campaigns: [{ ...campaign, state: "uncertain" }] }),
        ),
  );
  await vi.waitFor(() => expect(button("Verify with Google")).toBeDefined());
  expect(host.textContent).toContain("Verify with Google");
});

it("shows a loading state, then an error with a retry", async () => {
  await open(() =>
    Response.json(
      { error: { code: "ads_error", message: "Could not load Ads." } },
      { status: 500 },
    ),
  );
  await vi.waitFor(() =>
    expect(host.textContent).toContain("Could not load Ads."),
  );
  expect(button("Try again")).toBeDefined();
});

it("hides performance cards that have nothing behind them", async () => {
  await open((url) =>
    url.endsWith("/summary")
      ? Response.json({
          primaryStatus: "ELIGIBLE",
          spendMicros: 0,
          netRevenueMicros: 0,
          profitMicros: null,
          roas: null,
          sales: 0,
          qualified: 0,
          lost: 0,
          clicks: 0,
          impressions: 0,
          conversions: 0,
          asOf: "2030-01-02T00:00:00Z",
          pageLeads: null,
        })
      : Response.json(dashboardBody()),
  );
  await vi.waitFor(() =>
    expect(host.textContent).toContain("No impressions yet"),
  );
  const labels = Array.from(host.querySelectorAll("dt")).map(
    (item) => item.textContent,
  );
  expect(labels).not.toContain("ROAS");
  expect(labels).not.toContain("Profit after ads");
  expect(host.textContent).not.toContain("Leads on your landing page");
});

it("shows leads on the landing page without claiming they came from the ad", async () => {
  await open((url) =>
    url.endsWith("/summary")
      ? Response.json({
          primaryStatus: "ELIGIBLE",
          spendMicros: 50_000_000,
          netRevenueMicros: 0,
          profitMicros: null,
          roas: null,
          sales: 0,
          qualified: 0,
          lost: 0,
          clicks: 10,
          impressions: 100,
          conversions: 2,
          asOf: "2030-01-02T00:00:00Z",
          pageLeads: { path: "/contact", leads: 4, visitors: 3, days: 30 },
        })
      : Response.json(dashboardBody()),
  );
  await vi.waitFor(() =>
    expect(host.textContent).toContain("Leads on your landing page /contact"),
  );
  expect(host.textContent).toContain("4 from 3 visitors");
  expect(host.textContent).toContain("Uplumo cannot tell which of these came");
  expect(host.textContent).toContain("Average cost per click");
});
