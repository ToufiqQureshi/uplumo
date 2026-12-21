// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ReferralsPage } from "./ReferralsPage";
import {
  hasReferralCookie,
  referralLink,
  referralOverviewQueryOptions,
  type ReferralOverview,
} from "./referralsApi";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;

const emptyWallet = {
  pending: 0,
  available: 0,
  requested: 0,
  withdrawn: 0,
  canWithdraw: false,
};

function overview(over: Partial<ReferralOverview> = {}): ReferralOverview {
  return {
    code: "ABCD2345",
    referred: 0,
    paying: 0,
    wallets: [
      { currency: "USD", minWithdrawal: 5000, ...emptyWallet },
      { currency: "INR", minWithdrawal: 400000, ...emptyWallet },
    ],
    commissions: [],
    withdrawals: [],
    rates: [
      { item: "business", itemName: "Business plan", rateBps: 3000 },
      { item: "pro", itemName: "Pro plan", rateBps: 3000 },
      {
        item: "rifza_30",
        itemName: "GrowMy, AI SEO analyst (30 days)",
        rateBps: 1500,
      },
    ],
    months: 6,
    holdBusinessDays: 7,
    ...over,
  };
}

beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

async function show(data: ReferralOverview) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  });
  client.setQueryData(referralOverviewQueryOptions().queryKey, data);
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <ReferralsPage />
      </QueryClientProvider>,
    );
  });
}

it("shows the link and the server's rates, and hides empty wallets", async () => {
  await show(overview());
  const text = host.textContent ?? "";
  expect(text).toContain(`${window.location.origin}/?ref=ABCD2345`);
  expect(text).toContain("Pro plan30% of every payment");
  expect(text).toContain(
    "GrowMy, AI SEO analyst (30 days)15% of every payment",
  );
  expect(text).toContain("for 6 months from their first payment");
  expect(text).toContain("after 7 business days");
  expect(text).toContain("No earnings yet");
  expect(text).not.toContain("USD wallet");
  expect(text).not.toContain("INR wallet");
});

it("shows pending money but offers no withdrawal below the minimum", async () => {
  await show(
    overview({
      wallets: [
        {
          currency: "INR",
          minWithdrawal: 400000,
          ...emptyWallet,
          pending: 74970,
          nextAvailableAt: "2026-12-30T10:00:00Z",
          available: 149940,
        },
      ],
    }),
  );
  const text = host.textContent ?? "";
  expect(text).toContain("INR wallet");
  expect(text).toContain("Minimum withdrawal ₹4,000");
  expect(text).toContain("₹749.70");
  expect(text).toContain("₹1,499.40");
  expect(host.querySelector("form")).toBeNull();
});

it("sends one withdrawal request with the payout details", async () => {
  const fetchMock = vi.fn(
    async (_url: string, _init?: RequestInit) =>
      new Response(
        JSON.stringify({
          id: "w1",
          currency: "USD",
          amount: 6210,
          status: "requested",
          createdAt: "2026-12-21T10:00:00Z",
        }),
        { status: 201, headers: { "Content-Type": "application/json" } },
      ),
  );
  vi.stubGlobal("fetch", fetchMock);
  await show(
    overview({
      wallets: [
        {
          currency: "USD",
          minWithdrawal: 5000,
          ...emptyWallet,
          available: 6210,
          canWithdraw: true,
        },
      ],
    }),
  );
  const input = host.querySelector("input")!;
  const button = host.querySelector<HTMLButtonElement>("form button")!;
  expect(button.textContent).toBe("Withdraw $62.10");
  await act(async () => {
    Object.getOwnPropertyDescriptor(
      HTMLInputElement.prototype,
      "value",
    )!.set!.call(input, "paypal: me@example.test");
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await act(async () => {
    button.click();
    button.click();
  });
  const posts = fetchMock.mock.calls.filter(
    ([url]) => url === "/api/v1/referrals/withdrawals",
  );
  expect(posts).toHaveLength(1);
});

it("detects the referral cookie and builds the link", () => {
  expect(hasReferralCookie("a=1; uplumo_ref=ABCD2345")).toBe(true);
  expect(hasReferralCookie("uplumo_referrer=x; b=2")).toBe(false);
  expect(hasReferralCookie("")).toBe(false);
  expect(referralLink("ABCD2345", "https://uplumo.com")).toBe(
    "https://uplumo.com/?ref=ABCD2345",
  );
});
