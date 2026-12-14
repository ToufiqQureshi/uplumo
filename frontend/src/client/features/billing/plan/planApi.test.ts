import { describe, expect, it, vi } from "vitest";
import { ApiError } from "@/client/lib/uplumoApi";
import {
  billingPlansQueryOptions,
  billingStatusQueryOptions,
  cancelSubscription,
  createCheckout,
  describeStatus,
  formatPrice,
  priceIn,
  taxNote,
  waitForPaidPlan,
} from "./planApi";

function respondWith(body: unknown) {
  return vi.spyOn(globalThis, "fetch").mockResolvedValue(Response.json(body));
}

const usage = {
  sites: { used: 1, limit: 1, exceeded: false },
  members: { used: 1, limit: 1, exceeded: false },
  trackedKeywords: { used: 0, limit: 0, exceeded: false },
};

describe("billing status", () => {
  it.each([
    {
      plan: "free",
      status: "none",
      currency: "",
      checkoutCurrency: "INR",
      paddleClientToken: "",
      currentPeriodEnd: null,
      cancelAtPeriodEnd: false,
      unlimited: false,
      paymentsConfigured: false,
      availablePlans: [],
      usage,
    },
    // Go encodes time.Time as RFC 3339, with fractional seconds and an offset.
    {
      plan: "pro",
      status: "active",
      currency: "USD",
      checkoutCurrency: "USD",
      paddleClientToken: "live_test_token",
      currentPeriodEnd: "2026-11-07T10:15:30.123456+05:30",
      cancelAtPeriodEnd: true,
      unlimited: false,
      paymentsConfigured: true,
      availablePlans: ["pro"],
      usage,
    },
  ])("accepts $plan / $status", async (body) => {
    respondWith(body);
    await expect(billingStatusQueryOptions.queryFn()).resolves.toEqual(body);
  });

  it.each([
    { plan: "enterprise", status: "active", currentPeriodEnd: null },
    { plan: "basic", status: "active", currentPeriodEnd: "next month" },
    // A currency the server never bills in.
    {
      plan: "free",
      status: "none",
      currency: "",
      checkoutCurrency: "EUR",
      currentPeriodEnd: null,
      cancelAtPeriodEnd: false,
      unlimited: false,
      paymentsConfigured: true,
      availablePlans: [],
      usage,
    },
    { plan: "pro", status: "active" },
  ])("rejects %o", async (body) => {
    respondWith(body);
    await expect(billingStatusQueryOptions.queryFn()).rejects.toBeInstanceOf(
      ApiError,
    );
  });
});

describe("createCheckout", () => {
  it.each([
    { provider: "razorpay", subscriptionId: "sub_1", keyId: "rzp_live_x" },
    { provider: "paddle", transactionId: "txn_1", clientToken: "live_x" },
  ])("accepts a $provider checkout", async (body) => {
    respondWith(body);
    await expect(createCheckout("pro", "INR")).resolves.toEqual(body);
  });

  it.each([
    { provider: "paddle", subscriptionId: "sub_1", keyId: "rzp_live_x" },
    { provider: "paddle", transactionId: "txn_1", clientToken: "" },
    { provider: "stripe", transactionId: "txn_1", clientToken: "live_x" },
  ])("rejects a checkout it cannot open: %j", async (body) => {
    respondWith(body);
    await expect(createCheckout("pro", "USD")).rejects.toBeInstanceOf(ApiError);
  });

  it("POSTs the currency shown and rejects a session without a Razorpay key", async () => {
    const fetchMock = respondWith({
      provider: "razorpay",
      subscriptionId: "sub_1",
      keyId: "",
    });
    await expect(createCheckout("pro", "USD")).rejects.toBeInstanceOf(ApiError);
    expect(fetchMock.mock.calls[0]).toMatchObject([
      "/api/v1/billing/checkout",
      {
        method: "POST",
        body: JSON.stringify({ plan: "pro", currency: "USD" }),
      },
    ]);
  });

  it("surfaces a currency change as its own error code", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      Response.json(
        {
          error: {
            code: "currency_changed",
            message: "Prices changed for your location.",
          },
        },
        { status: 409 },
      ),
    );
    await expect(createCheckout("basic", "INR")).rejects.toMatchObject({
      status: 409,
      code: "currency_changed",
    });
  });
});

describe("formatPrice", () => {
  it.each([
    [2499, "INR", "₹2,499"],
    [100000, "INR", "₹1,00,000"],
    [39, "USD", "$39"],
    [1000, "USD", "$1,000"],
  ] as const)("%d %s reads %s", (amount, currency, want) => {
    expect(formatPrice(amount, currency)).toBe(want);
  });

  it("says dollar prices are before tax", () => {
    expect(taxNote("USD")).toBe(" + tax");
    expect(taxNote("INR")).toBe("");
  });

  it("picks the catalog price in the currency", () => {
    const item = { priceInr: 2499, priceUsd: 39 };
    expect(priceIn(item, "INR")).toBe(2499);
    expect(priceIn(item, "USD")).toBe(39);
  });
});

describe("cancelSubscription", () => {
  it("POSTs and returns the plan that results", async () => {
    const body = {
      plan: "pro",
      status: "active",
      currency: "INR",
      checkoutCurrency: "INR",
      paddleClientToken: "",
      currentPeriodEnd: "2026-11-07T10:15:30Z",
      cancelAtPeriodEnd: true,
      unlimited: false,
      paymentsConfigured: true,
      availablePlans: ["pro"],
      usage,
    };
    const fetchMock = respondWith(body);
    await expect(cancelSubscription()).resolves.toEqual(body);
    expect(fetchMock.mock.calls[0]).toMatchObject([
      "/api/v1/billing/cancel",
      { method: "POST" },
    ]);
  });

  it("rejects an answer that does not say whether Pro was cancelled", async () => {
    respondWith({ plan: "pro", status: "active", currentPeriodEnd: null });
    await expect(cancelSubscription()).rejects.toBeInstanceOf(ApiError);
  });
});

describe("describeStatus", () => {
  // The Go API sends these exact values; a missing mapping shows raw words.
  it.each([
    ["none", "Free", true],
    ["created", "Awaiting payment", true],
    ["active", "Active", false],
    ["halted", "Payment failed", false],
    ["paused", "Paused", false],
    ["cancelled", "Cancelled", true],
    ["expired", "Expired", true],
  ])("%s reads %s, upgrade offered: %s", (status, label, canUpgrade) => {
    expect(describeStatus(status)).toMatchObject({ label, canUpgrade });
  });

  it("shows an unknown status as sent", () => {
    expect(describeStatus("on_hold")).toEqual({
      label: "on_hold",
      canUpgrade: true,
    });
  });
});

describe("billing plans", () => {
  const plan = {
    id: "basic",
    name: "Basic",
    priceInr: 999,
    priceUsd: 15,
    summary: "For one site.",
    sites: 1,
    members: 1,
    trackedKeywords: 50,
    monthlyCredits: 4000,
    previous: "Free",
    adds: [{ title: "Full site audit", detail: "Up to 10,000 pages." }],
  };

  it("returns the catalog the Go API sends", async () => {
    const fetchMock = respondWith({ plans: [plan] });
    await expect(billingPlansQueryOptions.queryFn()).resolves.toEqual([plan]);
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/v1/billing/plans");
  });

  it.each([
    { plans: [{ ...plan, id: "enterprise" }] },
    { plans: [{ ...plan, priceInr: "999" }] },
    { plans: [{ ...plan, priceInr: -1 }] },
    { plans: [{ ...plan, priceUsd: undefined }] },
    { plans: [{ ...plan, adds: [{ title: "", detail: "x" }] }] },
    { plans: [{ ...plan, trackedKeywords: -1 }] },
    {},
  ])("rejects a catalog it cannot trust: %j", async (body) => {
    respondWith(body);
    await expect(billingPlansQueryOptions.queryFn()).rejects.toBeInstanceOf(
      ApiError,
    );
  });
});

function statusResponse(plan: string, state: string) {
  return Response.json({
    plan,
    status: state,
    currency: "",
    checkoutCurrency: "INR",
    paddleClientToken: "",
    currentPeriodEnd: null,
    cancelAtPeriodEnd: false,
    unlimited: false,
    paymentsConfigured: true,
    availablePlans: ["basic", "pro", "business"],
    usage,
  });
}

describe("waitForPaidPlan", () => {
  it("keeps reading until the webhook has switched the plan", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(statusResponse("free", "created"))
      .mockResolvedValueOnce(statusResponse("free", "created"))
      .mockResolvedValueOnce(statusResponse("pro", "active"));
    await expect(waitForPaidPlan(0)).resolves.toMatchObject({
      plan: "pro",
      status: "active",
    });
    expect(fetchMock).toHaveBeenCalledTimes(3);
  });

  it("gives up after the last attempt and returns what it read", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockImplementation(() =>
        Promise.resolve(statusResponse("free", "created")),
      );
    await expect(waitForPaidPlan(0, 4)).resolves.toMatchObject({
      plan: "free",
    });
    expect(fetchMock).toHaveBeenCalledTimes(4);
  });
});
