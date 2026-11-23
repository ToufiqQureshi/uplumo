import { describe, expect, it } from "vitest";
import type { Ga4Field, Ga4Report } from "./ga4Api";
import { analyseReport } from "./ga4ReportInsights";

const range = {
  current: { startDate: "2026-11-01", endDate: "2026-11-03" },
  previous: { startDate: "2026-10-29", endDate: "2026-10-31" },
  timeZone: "Asia/Kolkata",
  currency: "INR",
};

const fields: Ga4Field[] = [
  {
    apiName: "sessions",
    uiName: "Sessions",
    description: "",
    category: "Session",
    type: "TYPE_INTEGER",
    custom: false,
  },
  {
    apiName: "bounceRate",
    uiName: "Bounce rate",
    description: "",
    category: "Session",
    type: "TYPE_FLOAT",
    custom: false,
  },
];

function report(rows: Ga4Report["rows"]): Ga4Report {
  return {
    range,
    dimensions: ["country"],
    metrics: ["sessions", "bounceRate"],
    rows,
    totalRowCount: rows.length,
    totals: { sessions: 1000, bounceRate: 0.4 },
    previousTotals: { sessions: 800, bounceRate: 0.45 },
    offset: 0,
    limitedData: false,
  };
}

describe("custom report analysis", () => {
  it("reads totals, the top row, movers and weak rows", () => {
    const result = analyseReport(
      report([
        {
          dimensions: { country: "India" },
          current: { sessions: 600, bounceRate: 0.3 },
          previous: { sessions: 300, bounceRate: 0.4 },
        },
        {
          dimensions: { country: "Brazil" },
          current: { sessions: 300, bounceRate: 0.75 },
          previous: { sessions: 400, bounceRate: 0.5 },
        },
        {
          dimensions: { country: "日本" },
          current: { sessions: 5, bounceRate: 1 },
          previous: null,
        },
      ]),
      fields,
    );
    expect(result.insights.map((i) => i.text)).toEqual([
      "Sessions up 25%: 800 → 1,000.",
      "India brings 60% of all sessions.",
      "Biggest gain: India gained 300 sessions (+100%).",
      "Biggest drop: Brazil lost 100 sessions (-25%).",
      "Weakest bounce rate: Brazil at 75.0% (whole site: 40.0%).",
    ]);
    // The 5-session row is too small to judge.
    expect([...result.flaggedRows]).toEqual([1]);
  });

  it("skips shares when rows are not sorted by the counted metric", () => {
    const result = analyseReport(
      report([
        {
          dimensions: { country: "A" },
          current: { sessions: 10, bounceRate: 0.4 },
          previous: null,
        },
        {
          dimensions: { country: "B" },
          current: { sessions: 900, bounceRate: 0.4 },
          previous: null,
        },
      ]),
      fields,
    );
    expect(result.insights.some((i) => i.text.includes("brings"))).toBe(false);
  });

  it("names no row-to-row winners from one page of a longer report", () => {
    const page = report([
      {
        dimensions: { country: "India" },
        current: { sessions: 600, bounceRate: 0.9 },
        previous: { sessions: 300, bounceRate: 0.4 },
      },
      {
        dimensions: { country: "Brazil" },
        current: { sessions: 300, bounceRate: 0.4 },
        previous: { sessions: 400, bounceRate: 0.5 },
      },
    ]);
    page.totalRowCount = 51;
    const texts = analyseReport(page, fields).insights.map((i) => i.text);
    expect(texts.some((t) => /Biggest|Weakest/.test(t))).toBe(false);
    expect(texts).toContain(
      "This report has 51 rows, more than one page, so biggest gains, drops and weak rows are not named. Add a filter to see them for fewer rows.",
    );
    page.offset = 50;
    expect(
      analyseReport(page, fields).insights.some((i) =>
        i.text.includes("brings"),
      ),
    ).toBe(false);
  });

  it("never flags GA4's (not set) row as needing attention", () => {
    const result = analyseReport(
      report([
        {
          dimensions: { country: "India" },
          current: { sessions: 600, bounceRate: 0.3 },
          previous: null,
        },
        {
          dimensions: { country: "(not set)" },
          current: { sessions: 300, bounceRate: 0.95 },
          previous: null,
        },
      ]),
      fields,
    );
    expect(result.flaggedRows.size).toBe(0);
    expect(result.insights.some((i) => i.text.includes("(not set)"))).toBe(
      false,
    );
  });

  it("handles a report with no rows", () => {
    expect(analyseReport(report([]), fields).flaggedRows.size).toBe(0);
  });
});
