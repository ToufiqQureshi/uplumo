// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Opportunity } from "@/client/features/search-performance/opportunitiesApi";
import { OpportunityCard } from "./OpportunityCard";

vi.mock("@tanstack/react-router", () => ({ useNavigate: () => vi.fn() }));
vi.mock("@/client/features/content-editor/EditPageButton", () => ({
  EditPageButton: ({ url, keyword }: { url: string; keyword?: string }) => (
    <button>{`edit-page ${url} ${keyword ?? ""}`}</button>
  ),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const metrics = {
  position: 17.2,
  targetPosition: 5,
  clicks: 0,
  impressions: 468,
  ctr: 0,
  windowDays: 91,
};

function card(overrides: Partial<Opportunity>): Opportunity {
  return {
    id: "o1",
    kind: "striking_distance",
    action: "edit_page",
    query: "google keyword ranking checker",
    page: "https://example.com/keyword-rank-tracker",
    impactClicks: 8.4,
    metrics,
    enrichment: null,
    steps: ["Do it."],
    status: "new",
    statusAt: null,
    createdAt: "2026-12-09T10:00:00Z",
    draftId: "",
    ...overrides,
  };
}

let host: HTMLDivElement;
let root: Root;

beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
});

async function show(item: Opportunity) {
  await act(async () => {
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <OpportunityCard projectId="p1" item={item} />
      </QueryClientProvider>,
    );
  });
}

it("shows a grouped card with its strongest searches and how many more", async () => {
  await show(
    card({
      metrics: {
        ...metrics,
        queryCount: 52,
        queries: [
          {
            query: "google keyword ranking checker",
            impressions: 18,
            clicks: 0,
            position: 18.4,
          },
          {
            query: "keyword tracker google",
            impressions: 10,
            clicks: 0,
            position: 16,
          },
        ],
      },
    }),
  );
  expect(host.textContent).toContain("Strongest searches on this page");
  expect(host.textContent).toContain("keyword tracker google");
  expect(host.textContent).toContain("and 50 more");
  expect(host.textContent).toContain(
    "edit-page https://example.com/keyword-rank-tracker google keyword ranking checker",
  );
});

it("lists nothing extra for a card about one search", async () => {
  await show(card({}));
  expect(host.textContent).not.toContain("Strongest searches");
});

it("shows unexpected addresses once and gives a safe next step for saved warnings", async () => {
  await show(
    card({
      kind: "foreign_hosts",
      action: "open_page",
      query: "",
      page: "https://unknown.example.com/",
      metrics: {
        ...metrics,
        hosts: [
          {
            host: "unknown.example.com",
            clicks: 42,
            page: "https://unknown.example.com/",
          },
        ],
      },
      steps: ["Open unknown.example.com and remove its DNS record."],
    }),
  );
  expect(host.textContent?.match(/unknown\.example\.com/g)).toHaveLength(1);
  expect(host.textContent).toContain("Ask whoever manages your website");
  expect(host.querySelector("article a")).toBeNull();
});

it("a page that dropped out of Google is checked, not edited", async () => {
  await show(
    card({
      kind: "dropped_page",
      action: "open_page",
      query: "",
      page: "https://example.com/old-offer",
      impactClicks: 33,
      metrics: { ...metrics, impressions: 0, clicksByWindow: [300, 150, 0] },
    }),
  );
  expect(host.textContent).toContain("Page dropped out of Google");
  expect(host.textContent).toContain("Clicks before");
  expect(host.textContent).toContain("300");
  expect(host.textContent).not.toContain("edit-page");
  expect(host.textContent).not.toContain("Impressions (");
  expect(host.querySelector("article a")?.getAttribute("href")).toBe(
    "https://example.com/old-offer",
  );
});

it("a weak page is improved in the editor, not written again", async () => {
  await show(card({ kind: "weak_page", query: "how to clean suede shoes" }));
  expect(host.textContent).toContain("Page ranks too low");
  expect(host.textContent).toContain(
    "edit-page https://example.com/keyword-rank-tracker how to clean suede shoes",
  );
  expect(host.textContent).not.toContain("Write new article");
});
