import { describe, expect, it } from "vitest";
import { trendRows } from "./SearchPerformanceTrend";

const range = {
  startDate: "2026-11-01",
  endDate: "2026-11-04",
  prevStartDate: "2026-10-01",
  prevEndDate: "2026-10-04",
  comparisonAvailable: true,
};
const row = (date: string, clicks: number) => ({
  date,
  clicks,
  impressions: clicks * 10,
});

describe("trendRows", () => {
  it("pairs each day with the same day of the earlier window, by position in the window", () => {
    // 2 Nov has no data in the period, and 1 Oct none in the earlier window.
    const rows = trendRows(
      {
        range,
        daily: [row("2026-11-01", 5), row("2026-11-03", 7)],
        prevDaily: [row("2026-10-03", 3), row("2026-10-04", 4)],
      },
      "clicks",
    );
    expect(rows).toEqual([
      {
        date: "2026-11-01",
        clicks: 5,
        impressions: 50,
        earlier: undefined,
        earlierDate: undefined,
      },
      {
        date: "2026-11-03",
        clicks: 7,
        impressions: 70,
        earlier: 3,
        earlierDate: "2026-10-03",
      },
    ]);
  });

  it("follows the metric on show", () => {
    const rows = trendRows(
      {
        range,
        daily: [row("2026-11-04", 5)],
        prevDaily: [row("2026-10-04", 4)],
      },
      "impressions",
    );
    expect(rows[0].earlier).toBe(40);
  });

  it("draws no earlier line when the comparison is unavailable", () => {
    const rows = trendRows(
      {
        range: { ...range, comparisonAvailable: false },
        daily: [row("2026-11-01", 5)],
        prevDaily: [row("2026-10-01", 4)],
      },
      "clicks",
    );
    expect(rows[0].earlier).toBeUndefined();
  });
});
