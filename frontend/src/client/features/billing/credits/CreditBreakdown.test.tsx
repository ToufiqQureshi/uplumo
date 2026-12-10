import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { CreditBreakdown } from "./CreditBreakdown";
import type { BillingUsage } from "@/client/features/billing/usageApi";

function usage(overrides: Partial<BillingUsage> = {}): BillingUsage {
  return {
    plan: "business",
    unlimited: false,
    chargesCredits: true,
    balanceCredits: 100,
    monthlyCredits: 1000,
    periodStart: "2026-12-01T00:00:00Z",
    periodEnd: null,
    spent: [],
    costs: [],
    ...overrides,
  };
}

describe("CreditBreakdown", () => {
  it("speaks of the billing month for a workspace that has one", () => {
    const html = renderToStaticMarkup(<CreditBreakdown usage={usage()} />);
    expect(html).toContain("This billing month");
    expect(html).toContain("No credits used this month.");
  });

  it("speaks of the last 30 days for an unlimited workspace, like the chart under it", () => {
    const html = renderToStaticMarkup(
      <CreditBreakdown usage={usage({ unlimited: true })} />,
    );
    expect(html).toContain("The last 30 days");
    expect(html).toContain("No credits used in the last 30 days.");
    expect(html).not.toContain("billing month");
  });

  it("lists what was spent without the empty line", () => {
    const html = renderToStaticMarkup(
      <CreditBreakdown
        usage={usage({
          unlimited: true,
          spent: [{ feature: "ai_writing", credits: 1918 }],
        })}
      />,
    );
    expect(html).toContain("AI writing");
    expect(html).not.toContain("No credits used");
  });
});
