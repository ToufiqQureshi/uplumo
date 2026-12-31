// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { apiRequest } from "@/client/lib/uplumoApi";
import { type } from "@/client/components/domTestKit";
import { OpportunitiesTab } from "./OpportunitiesTab";

const navigate = vi.hoisted(() => vi.fn());

vi.mock("@/client/lib/uplumoApi", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  apiRequest: vi.fn(),
}));
vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: ReactNode }) => <a href="/x">{children}</a>,
  useNavigate: () => navigate,
}));
vi.mock("@/client/features/integrations/GoogleConnectionCard", () => ({
  GoogleConnectionCard: () => <div>connect-google-card</div>,
}));
vi.mock("@/client/features/content-editor/EditPageButton", () => ({
  EditPageButton: ({ url, keyword }: { url: string; keyword?: string }) => (
    <button>{`edit-page ${url} ${keyword ?? ""}`}</button>
  ),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const metrics = {
  position: 11.2,
  targetPosition: 5,
  clicks: 5,
  impressions: 900,
  ctr: 0.005,
  windowDays: 91,
};

const base = {
  allowed: true,
  weeklyLimit: 5,
  gscConnected: true,
  schedule: {
    enabled: false,
    weekday: 1,
    maxCredits: 23,
    nextRunTomorrow: false,
    enrichment: true,
  },
  credits: 1000,
  freeRunAvailable: true,
  latestRun: null,
  opportunities: [],
  hasProofs: false,
};

const edit = {
  id: "o1",
  kind: "striking_distance",
  action: "edit_page",
  query: "red shoes",
  page: "https://example.com/red",
  impactClicks: 40.4,
  metrics,
  enrichment: {
    volume: 1200,
    difficulty: null,
    cpc: null,
    labsStatus: "ok",
    serpStatus: "ok",
    topResults: [
      {
        position: 1,
        domain: "rival.com",
        url: "https://rival.com",
        title: "R",
      },
    ],
    features: {
      peopleAlsoAsk: true,
      featuredSnippet: false,
      aiOverview: false,
    },
    questions: [],
    competitors: [],
  },
  steps: ["Add a section on “Sizing”: 3 of the top 3 results have it."],
  status: "new",
  statusAt: null,
  createdAt: "2026-12-09T10:00:00Z",
};
const gap = {
  ...edit,
  id: "o2",
  kind: "content_gap",
  action: "new_article",
  query: "how to clean suede",
  page: "",
  impactClicks: 8,
  enrichment: null,
  steps: ["Write a new article."],
};

let host: HTMLDivElement;
let root: Root;
let client: QueryClient;
let overview: unknown;

beforeEach(async () => {
  overview = base;
  vi.mocked(apiRequest).mockReset();
  vi.mocked(apiRequest).mockImplementation((path, schema) => {
    if (String(path).endsWith("/overview")) {
      return Promise.resolve(schema.parse(overview));
    }
    if (String(path).endsWith("/preview")) {
      return Promise.resolve(
        schema.parse({
          startDate: "2026-09-01",
          endDate: "2026-11-30",
          truncated: false,
          items: [
            {
              kind: "ctr_gap",
              page: "https://example.com/rooms/",
              query: "rooms and suites",
              evidence: [
                {
                  query: "rooms and suites",
                  clicks: 10,
                  impressions: 1000,
                  position: 7,
                },
              ],
              nextStep:
                "Review the title and description people see on Google.",
            },
          ],
        }),
      );
    }
    if (String(path).endsWith("/draft")) {
      return Promise.resolve(schema.parse({ draftId: "draft-1" }));
    }
    if (String(path).endsWith("/run-free")) {
      return Promise.resolve(
        schema.parse({
          id: "r1",
          week: "2026-W50",
          trigger: "free_button",
          status: "running",
          free: true,
          maxCredits: 23,
          creditsCharged: 0,
          opportunities: 0,
          skipReason: "",
          error: "",
          startedAt: "2026-12-09T10:00:00Z",
          finishedAt: null,
        }),
      );
    }
    return Promise.reject(new Error(`unexpected call ${String(path)}`));
  });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  client = new QueryClient();
});

afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
});

async function show() {
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <OpportunitiesTab projectId="p1" />
      </QueryClientProvider>,
    );
  });
  await vi.waitFor(() => expect(host.textContent).not.toBe(""));
}

function calls() {
  return vi.mocked(apiRequest).mock.calls.map((call) => String(call[0]));
}

it("opening the tab makes one free read and nothing else", async () => {
  overview = { ...base, opportunities: [edit, gap] };
  await show();
  expect(calls()).toEqual(["/api/v1/projects/p1/opportunities/overview"]);
  expect(host.textContent).toContain("red shoes");
});

it("turns plain filters into literal regex and only searches after a click", async () => {
  await show();
  await vi.waitFor(() =>
    expect(host.textContent).toContain("Find pages to improve"),
  );
  type("Pages to include", "/rooms/, /offers/");
  type("Searches to exclude", "A+ hotel");
  expect(calls()).toEqual(["/api/v1/projects/p1/opportunities/overview"]);
  const button = [...host.querySelectorAll("button")].find((item) =>
    item.textContent?.startsWith("Find opportunities"),
  );
  expect(button).toBeDefined();
  await act(async () => button?.click());
  await vi.waitFor(() =>
    expect(host.textContent).toContain("1,000 times shown"),
  );
  expect(calls()).toEqual([
    "/api/v1/projects/p1/opportunities/overview",
    "/api/v1/projects/p1/opportunities/preview",
  ]);
  expect(vi.mocked(apiRequest).mock.calls[1]?.[3]).toEqual({
    includePages: "(?i)(?:/rooms/|/offers/)",
    excludeQueries: "(?i)(?:A\\+ hotel)",
  });
  expect(host.textContent).toContain("Review the title and description");
  expect(host.textContent).toContain(
    "edit-page https://example.com/rooms/ rooms and suites",
  );
});

it("locks the tab on a plan without opportunities", async () => {
  overview = { ...base, allowed: false, weeklyLimit: 0 };
  await show();
  expect(host.textContent).toContain("paid plans");
  expect(host.textContent).toContain("See plans");
  expect(host.textContent).not.toContain("Run every");
  expect(host.textContent).not.toContain("Run now");
});

it("asks to connect Search Console before anything else", async () => {
  overview = { ...base, gscConnected: false };
  await show();
  expect(host.textContent).toContain("connect-google-card");
  expect(host.textContent).not.toContain("Run now");
});

it("states the exact maximum before the schedule is switched on", async () => {
  await show();
  expect(host.textContent).toContain("Every Monday, at most 23 credits.");
  expect(host.textContent).toContain(
    "Nothing is bought until you switch it on",
  );
  expect(host.textContent).not.toMatch(/about 23|around 23/);
  expect(host.textContent).toContain("Nothing has run yet");
});

it("shows the next run the day before, with the credits you have", async () => {
  overview = {
    ...base,
    schedule: {
      ...base.schedule,
      enabled: true,
      nextRun: "2026-12-08",
      nextRunTomorrow: true,
    },
    credits: 10,
  };
  await show();
  expect(host.textContent).toContain(
    "Next run: Tue, Dec 8, at most 23 credits; you have 10 credits.",
  );
  expect(host.textContent).toContain("Tomorrow");
  expect(host.textContent).toContain("You do not have enough credits");
});

it("offers the free run once, and one click makes one request", async () => {
  await show();
  const button = [...host.querySelectorAll("button")].find((b) =>
    b.textContent?.includes("Run now (free)"),
  );
  expect(button).toBeDefined();
  await act(async () => {
    button?.click();
    button?.click();
  });
  const starts = calls().filter((path) => path.endsWith("/run-free"));
  expect(starts).toHaveLength(1);
  await vi.waitFor(() =>
    expect(host.textContent).not.toContain("Run now (free)"),
  );
});

it("Write new article asks the server for the card's draft once per click and opens it", async () => {
  overview = { ...base, opportunities: [gap] };
  navigate.mockClear();
  await show();
  const button = [...host.querySelectorAll("button")].find((b) =>
    b.textContent?.includes("Write new article"),
  );
  await act(async () => {
    button?.click();
    button?.click();
  });
  const drafts = calls().filter((path) =>
    path.endsWith("/opportunities/draft"),
  );
  expect(drafts).toEqual(["/api/v1/projects/p1/opportunities/draft"]);
  expect(vi.mocked(apiRequest).mock.calls.at(-1)?.[3]).toEqual({ id: "o2" });
  await vi.waitFor(() =>
    expect(navigate).toHaveBeenCalledWith({
      to: "/p/$projectId/content-editor",
      params: { projectId: "p1" },
      search: { draft: "draft-1", keyword: "how to clean suede" },
    }),
  );
  // No draft is saved from the browser: the server owns it.
  expect(calls().some((path) => path.includes("/content/drafts"))).toBe(false);
});

it("hides the free run once it was used", async () => {
  overview = { ...base, freeRunAvailable: false };
  await show();
  expect(host.textContent).not.toContain("Run now");
});

it("gives a page card the editor and a gap card a new article, and hides what is missing", async () => {
  overview = { ...base, opportunities: [edit, gap] };
  await show();
  expect(host.textContent).toContain(
    "edit-page https://example.com/red red shoes",
  );
  expect(host.textContent).toContain("Write new article");
  expect(host.textContent).toContain("Searches a month");
  expect(host.textContent).toContain("rival.com");
  expect(host.textContent).toContain("People Also Ask");
  // The gap card has nothing bought: no volume, no rivals, no features for it.
  const cards = host.querySelectorAll("article");
  expect(cards).toHaveLength(2);
  const gapCard = [...cards].find((c) => c.textContent?.includes("suede"));
  expect(gapCard?.textContent).not.toContain("Searches a month");
  expect(gapCard?.textContent).not.toContain("Ranking above you");
  expect(host.textContent).not.toContain("Difficulty");
});

it("says why a run was skipped", async () => {
  overview = {
    ...base,
    latestRun: {
      id: "r",
      week: "2026-W50",
      trigger: "schedule",
      status: "skipped",
      free: false,
      maxCredits: 23,
      creditsCharged: 0,
      opportunities: 0,
      skipReason: "not_enough_credits",
      error: "",
      startedAt: "2026-12-09T06:00:00Z",
      finishedAt: "2026-12-09T06:00:01Z",
    },
  };
  await show();
  expect(host.textContent).toContain("needed up to 23 credits");
  expect(host.textContent).toContain("Nothing was charged");
});

it("puts the free address warning first and does not link to the address", async () => {
  const warning = {
    ...edit,
    id: "w1",
    kind: "foreign_hosts",
    action: "review_addresses",
    query: "",
    page: "https://geraitogel.example.com/",
    impactClicks: 0,
    enrichment: null,
    metrics: {
      ...metrics,
      impressions: 0,
      clicks: 0,
      hosts: [
        {
          host: "geraitogel.example.com",
          clicks: 1849,
          page: "https://geraitogel.example.com/",
        },
      ],
    },
    steps: ["Ask whoever manages your website to check these addresses."],
  };
  overview = { ...base, opportunities: [edit, warning] };
  await show();
  const cards = [...host.querySelectorAll("article")];
  expect(cards[0]?.textContent).toContain("Check these website addresses");
  expect(cards[0]?.textContent).toContain(
    "geraitogel.example.com (1,849 clicks)",
  );
  expect(cards[0]?.textContent).not.toContain("Extra clicks a month");
  expect(cards[0]?.textContent).not.toContain("edit-page");
  expect(cards[0]?.querySelector("a")).toBeNull();
  expect(cards[0]?.textContent).toContain("Mark done");
  expect(cards[0]?.textContent).toContain("Ignore");
});
