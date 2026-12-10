// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type * as ApiModule from "@/client/lib/uplumoApi";
import type * as PlanApi from "@/client/features/billing/plan/planApi";
import { apiRequest } from "@/client/lib/uplumoApi";
import { daysLeft, RifzaAddOnCard, type RifzaOffer } from "./RifzaAddOnCard";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
}));
vi.mock("@/client/features/billing/plan/planApi", async (importOriginal) => ({
  ...(await importOriginal<typeof PlanApi>()),
  billingStatusQueryOptions: {
    queryKey: ["goBillingStatus"],
    queryFn: async () => ({ checkoutCurrency }),
  },
}));
vi.mock("@/client/lib/uplumoApi", async (importOriginal) => ({
  ...(await importOriginal<typeof ApiModule>()),
  apiRequest: vi.fn(),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const pack = {
  id: "rifza_30",
  name: "GrowMy, AI SEO analyst (30 days)",
  priceInr: 5499,
  priceUsd: 69,
  rifzaDays: 30,
  rifzaCredits: 15000,
};
const notBought: RifzaOffer = {
  active: false,
  activeUntil: null,
  creditsLeft: 0,
  unlimited: false,
  canBuy: true,
  pack,
};

let host: HTMLDivElement;
let root: Root;

// The checkout currency the server decided for this browser.
let checkoutCurrency: "INR" | "USD" = "INR";

function respond(offer: RifzaOffer, currency: "INR" | "USD" = "INR") {
  checkoutCurrency = currency;
  vi.mocked(apiRequest).mockImplementation(async (path, schema) => {
    if (path === "/api/v1/billing/rifza") return schema.parse(offer);
    throw new Error(`unexpected request ${path}`);
  });
}

async function show(canManageBilling = true) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <RifzaAddOnCard canManageBilling={canManageBilling} />
      </QueryClientProvider>,
    );
  });
  for (let i = 0; i < 5; i++) {
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
  }
  return host.textContent ?? "";
}

beforeEach(() => {
  vi.mocked(apiRequest).mockReset();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

it("counts a part day as a day left", () => {
  const now = Date.parse("2026-12-10T12:00:00Z");
  expect(daysLeft("2026-12-13T11:00:00Z", now)).toBe(3);
  expect(daysLeft("2026-12-10T13:00:00Z", now)).toBe(1);
  expect(daysLeft("2026-12-09T00:00:00Z", now)).toBe(0);
});

it("offers GrowMy at the catalog price in rupees", async () => {
  respond(notBought);
  expect(await show()).toContain("Get GrowMy for ₹5,499");
});

it("offers GrowMy in dollars plus tax outside India", async () => {
  respond(notBought, "USD");
  expect(await show()).toContain("Get GrowMy for $69 + tax");
});

it("shows the days and credits left and offers a renewal", async () => {
  const until = new Date(Date.now() + 12 * 86_400_000 - 60_000).toISOString();
  respond({
    ...notBought,
    active: true,
    activeUntil: until,
    creditsLeft: 4200,
  });
  const text = await show();
  expect(text).toContain("12 days left");
  expect(text).toContain("4,200 GrowMy credits left of 15,000");
  expect(text).toContain("Renew for ₹5,499");
  expect(text).toContain("adds 30 days to the time left");
});

it("sends a free workspace to the plans", async () => {
  respond({ ...notBought, canBuy: false });
  const text = await show();
  expect(text).toContain("GrowMy is an add-on for paid plans");
  expect(text).not.toContain("Get GrowMy");
});

it("asks a member to get an owner to buy it", async () => {
  respond(notBought);
  const text = await show(false);
  expect(text).toContain("Ask a workspace owner or admin");
  expect(text).not.toContain("Get GrowMy");
});

it("needs no purchase on a staff workspace", async () => {
  respond({ ...notBought, active: true, unlimited: true, canBuy: false });
  const text = await show();
  expect(text).toContain("Included for your workspace");
  expect(text).not.toContain("paid plans");
});
