// @vitest-environment happy-dom
import { act, createElement, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { getBacklinksOverview } from "@/client/features/backlinks/backlinksApi";
import { ApiError } from "@/client/lib/uplumoApi";
import { purchaseAllowed } from "@/client/lib/paidIntent";
import { backlinksIntentKey } from "@/client/features/backlinks/useBacklinksPageData";
import { OffPageCard } from "./OffPageCard";

vi.mock("@tanstack/react-router", async (original) => ({
  ...(await original<object>()),
  Link: (props: { children?: ReactNode }) =>
    createElement("a", null, props.children),
}));
vi.mock("@/client/features/backlinks/backlinksApi", () => ({
  getBacklinksOverview: vi.fn(),
}));
vi.mock("@/client/features/billing/credits/CreditCostHint", () => ({
  CreditCostHint: () => createElement("span", null, "About 63 credits"),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const overview = {
  target: "shop.example",
  displayTarget: "shop.example",
  scope: "domain" as const,
  summary: {
    rank: 120,
    backlinks: 5400,
    referringPages: 900,
    referringDomains: 310,
    brokenBacklinks: 12,
    brokenPages: 3,
    backlinksSpamScore: null,
    targetSpamScore: null,
    newBacklinks: null,
    lostBacklinks: null,
    newReferringDomains: 4,
    lostReferringDomains: null,
  },
  trends: [],
  newLostTrends: [],
  fetchedAt: "2026-12-06T10:00:00Z",
};

let root: Root;
let host: HTMLDivElement;
let projectId = "p1";
beforeEach(() => {
  vi.mocked(getBacklinksOverview).mockReset();
  // paidIntent remembers clicks per browser session: a new project per test
  // starts with nothing allowed.
  projectId = `p-${Math.random()}`;
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

// Lets the query settle and React commit what it shows.
const settle = () =>
  act(async () => {
    await new Promise((done) => setTimeout(done, 0));
  });

async function render(key = "initial") {
  await act(async () =>
    root.render(
      createElement(
        QueryClientProvider,
        { client: new QueryClient(), key },
        createElement(OffPageCard, {
          projectId,
          startUrl: "https://shop.example/rooms",
        }),
      ),
    ),
  );
  await settle();
}
const checkButton = () =>
  [...host.querySelectorAll("button")].find(
    (b) => b.textContent === "Check backlinks",
  );

it("reads only the cache on open and offers the paid check with its cost", async () => {
  vi.mocked(getBacklinksOverview).mockRejectedValue(
    new ApiError(409, "refresh_required", "Refresh to buy"),
  );
  await render();
  expect(getBacklinksOverview).toHaveBeenCalledTimes(1);
  expect(getBacklinksOverview).toHaveBeenCalledWith({
    projectId,
    target: "shop.example",
    scope: "domain",
    cachedOnly: true,
  });
  expect(checkButton()).toBeDefined();
  expect(host.textContent).toContain("About 63 credits");
  expect(host.querySelector("[role=alert]")).toBeNull();
});

it("buys once on a double click, then shows what was bought", async () => {
  vi.mocked(getBacklinksOverview).mockRejectedValueOnce(
    new ApiError(409, "refresh_required", "Refresh to buy"),
  );
  let finishPurchase: ((value: typeof overview) => void) | undefined;
  vi.mocked(getBacklinksOverview).mockImplementationOnce(
    () =>
      new Promise((done) => {
        finishPurchase = done;
      }),
  );
  await render();
  const button = checkButton();
  await act(async () => {
    button?.click();
    button?.click();
  });
  expect(getBacklinksOverview).toHaveBeenCalledTimes(2);
  expect(getBacklinksOverview).toHaveBeenLastCalledWith(
    expect.objectContaining({ cachedOnly: false }),
  );
  await act(async () => finishPurchase?.(overview));
  await settle();
  expect(host.textContent).toContain("Referring domains310");
  expect(host.textContent).toContain("Links to broken pages12");
  expect(host.textContent).not.toContain("Lost referring domains");
  expect(checkButton()).toBeUndefined();
  // The Backlinks page's tables still need their own click to buy.
  expect(
    purchaseAllowed(backlinksIntentKey(projectId, "shop.example", "domain")),
  ).toBe(false);

  vi.mocked(getBacklinksOverview).mockResolvedValueOnce(overview);
  await render("reopened");
  expect(getBacklinksOverview).toHaveBeenCalledTimes(3);
  expect(getBacklinksOverview).toHaveBeenLastCalledWith(
    expect.objectContaining({ cachedOnly: true }),
  );
});

it("says why a paid check failed", async () => {
  vi.mocked(getBacklinksOverview)
    .mockRejectedValueOnce(new ApiError(409, "refresh_required", "x"))
    .mockRejectedValueOnce(
      new ApiError(402, "insufficient_credits", "You have no credits left."),
    );
  await render();
  await act(async () => checkButton()?.click());
  await settle();
  expect(host.querySelector("[role=alert]")?.textContent).toBe(
    "You have no credits left.",
  );
  expect(getBacklinksOverview).toHaveBeenCalledTimes(2);
});

it("stays hidden on plans without Backlinks", async () => {
  vi.mocked(getBacklinksOverview).mockRejectedValue(
    new ApiError(402, "payment_required", "Upgrade"),
  );
  await render();
  expect(host.textContent).toBe("");
});
