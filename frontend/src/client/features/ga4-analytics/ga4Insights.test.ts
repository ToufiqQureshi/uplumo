import { beforeEach, describe, expect, it } from "vitest";
import type { Ga4Overview } from "./ga4Api";
import { ga4PresetDates } from "./Ga4DateRange";
import { reportRequest } from "./Ga4Explore";
import {
  formatDimension,
  formatMetric,
  isAdditive,
  metricKind,
} from "./ga4Fields";
import {
  buildOverviewInsights,
  change,
  channelStack,
  fillTrend,
  findProblemPages,
  spikeInsight,
  tileDelta,
} from "./ga4Insights";
import { comparable } from "./ga4ReportInsights";

const range = {
  current: { startDate: "2026-11-01", endDate: "2026-11-03" },
  previous: { startDate: "2026-10-29", endDate: "2026-10-31" },
  timeZone: "Asia/Kolkata",
  currency: "INR",
};

let overview: Ga4Overview;

beforeEach(() => {
  overview = {
    range,
    totals: {
      totalUsers: 1000,
      newUsers: 700,
      activeUsers: 950,
      sessions: 1400,
      engagedSessions: 800,
      bounceRate: 0.43,
      averageSessionDuration: 90,
      screenPageViews: 3000,
      keyEvents: 40,
      totalRevenue: 0,
    },
    previousTotals: {
      totalUsers: 800,
      newUsers: 600,
      activeUsers: 760,
      sessions: 1100,
      engagedSessions: 600,
      bounceRate: 0.5,
      averageSessionDuration: 80,
      screenPageViews: 2500,
      keyEvents: 50,
      totalRevenue: 0,
    },
    trend: [{ date: "20261102", activeUsers: 40, newUsers: 30, sessions: 55 }],
    audience: [
      { newVsReturning: "new", activeUsers: 700 },
      { newVsReturning: "returning", activeUsers: 300 },
      { newVsReturning: "(not set)", activeUsers: 5 },
    ],
    channels: [
      { sessionDefaultChannelGroup: "Organic Search", sessions: 900 },
      { sessionDefaultChannelGroup: "Direct", sessions: 300 },
    ],
    channelTrend: [
      {
        date: "20261101",
        sessionDefaultChannelGroup: "Organic Search",
        sessions: 400,
        engagedSessions: 300,
      },
      {
        date: "20261102",
        sessionDefaultChannelGroup: "Organic Search",
        sessions: 500,
        engagedSessions: 300,
      },
      {
        date: "20261102",
        sessionDefaultChannelGroup: "Direct",
        sessions: 300,
        engagedSessions: 100,
      },
    ],
    landingPages: [
      {
        landingPage: "/",
        sessions: 600,
        bounceRate: 0.35,
        averageSessionDuration: 120,
        keyEvents: 30,
      },
      {
        landingPage: "/pricing",
        sessions: 300,
        bounceRate: 0.8,
        averageSessionDuration: 20,
        keyEvents: 0,
      },
      {
        landingPage: "/tiny",
        sessions: 5,
        bounceRate: 1,
        averageSessionDuration: 1,
        keyEvents: 0,
      },
      {
        landingPage: "(not set)",
        sessions: 200,
        bounceRate: 0.95,
        averageSessionDuration: 2,
        keyEvents: 0,
      },
      {
        landingPage: "/blog",
        sessions: 100,
        bounceRate: 0.45,
        averageSessionDuration: 85,
        keyEvents: 10,
      },
    ],
    limitedData: false,
  };
});

describe("overview analysis", () => {
  it("explains visitors, audience, sources, bounce and conversions with the real numbers", () => {
    const texts = buildOverviewInsights(overview).map((i) => i.text);
    expect(texts).toContain(
      "Visitors up 25%: 800 → 1,000 compared with the previous period.",
    );
    expect(texts).toContain(
      "70% of visitors were new (700) and 30% came back (300).",
    );
    expect(texts).toContain(
      "Most visits come from Organic Search (64%), then Direct (21%).",
    );
    expect(texts).toContain(
      "43% of visits left without engaging (bounce rate), down 7 points.",
    );
    expect(texts).toContain("Key events down 20%: 50 → 40.");
    expect(texts).toContain(
      "/blog turns visits into key events best: 10.0% of its visits.",
    );
  });

  it("flags pages with real traffic that lose visitors, never tiny ones", () => {
    const problems = findProblemPages(overview);
    expect(problems.map((p) => p.page)).toEqual(["/pricing"]);
    expect(problems[0].reasons).toEqual([
      "80% leave without doing anything (site: 43%)",
      "visits last 20s (site: 1m 30s)",
    ]);
  });

  it("warns when visits grow but each visit gets much shorter", () => {
    overview.totals = {
      ...overview.totals,
      sessions: 387,
      averageSessionDuration: 53,
    };
    overview.previousTotals = {
      ...overview.previousTotals,
      sessions: 32,
      averageSessionDuration: 454,
    };
    const texts = buildOverviewInsights(overview).map((i) => i.text);
    expect(texts).toContain(
      "Visits grew 1109%, but the average visit fell from 7m 34s to 53s. Much of the new traffic is likely bots or people who did not find what they wanted, so do not count it as real growth yet.",
    );
  });

  it("says nothing for an empty property", () => {
    overview.totals = { ...overview.totals, totalUsers: null };
    expect(buildOverviewInsights(overview)).toEqual([]);
  });

  it("asks for key events only when there are none and enough visits", () => {
    overview.totals = { ...overview.totals, keyEvents: 0 };
    const bad = buildOverviewInsights(overview).filter((i) =>
      i.text.startsWith("No key events"),
    );
    expect(bad).toHaveLength(1);
  });

  it("does not compare against a tiny previous period", () => {
    overview.previousTotals = { ...overview.previousTotals, totalUsers: 3 };
    expect(
      buildOverviewInsights(overview).some((i) =>
        i.text.startsWith("Visitors"),
      ),
    ).toBe(false);
    expect(change(100, 3)).toBeNull();
    expect(change(100, null)).toBeNull();
  });

  it("fills every day of the period, zero where Google had no row", () => {
    expect(fillTrend(overview)).toEqual([
      { date: "2026-11-01", activeUsers: 0, newUsers: 0, sessions: 0 },
      { date: "2026-11-02", activeUsers: 40, newUsers: 30, sessions: 55 },
      { date: "2026-11-03", activeUsers: 0, newUsers: 0, sessions: 0 },
    ]);
  });
});

describe("spikes and the chart by source", () => {
  function tenDays(rows: Ga4Overview["channelTrend"]): Ga4Overview {
    return {
      ...overview,
      range: {
        ...range,
        current: { startDate: "2026-11-01", endDate: "2026-11-10" },
      },
      channelTrend: rows,
    };
  }
  const usualDays = Array.from({ length: 10 }, (_, i) => ({
    date: `202611${String(i + 1).padStart(2, "0")}`,
    sessionDefaultChannelGroup: "Organic Search",
    sessions: 8,
    engagedSessions: 6,
  }));

  it("names the day, the channel behind it and bot-like behaviour", () => {
    const spike = spikeInsight(
      tenDays([
        ...usualDays,
        {
          date: "20261105",
          sessionDefaultChannelGroup: "Direct",
          sessions: 70,
          engagedSessions: 3,
        },
      ]),
    );
    expect(spike?.tone).toBe("bad");
    expect(spike?.text).toMatch(
      /had 78 visits, about 10× a usual day \(8\)\. 70 of them came from Direct, and 96% of those left without engaging/,
    );
  });

  it("explains a real spike without calling it bots", () => {
    const spike = spikeInsight(
      tenDays([
        ...usualDays,
        {
          date: "20261105",
          sessionDefaultChannelGroup: "Organic Social",
          sessions: 40,
          engagedSessions: 30,
        },
      ]),
    );
    expect(spike?.tone).toBe("info");
    expect(spike?.text).toMatch(/40 of them came from Organic Social\.$/);
  });

  it("stays quiet on an ordinary month or a short period", () => {
    expect(spikeInsight(tenDays(usualDays))).toBeNull();
    expect(spikeInsight(overview)).toBeNull();
  });

  it("stacks the biggest channels and folds the rest into Other, with empty days at 0", () => {
    const { series, days } = channelStack(overview, 1);
    expect(series).toEqual([
      { key: "c0", label: "Organic Search" },
      { key: "c1", label: "Other" },
    ]);
    expect(days).toEqual([
      { date: "2026-11-01", c0: 400, c1: 0 },
      { date: "2026-11-02", c0: 500, c1: 300 },
      { date: "2026-11-03", c0: 0, c1: 0 },
    ]);
  });

  it("compares only with a previous period big enough to mean something", () => {
    expect(tileDelta(350, 19, 19)).toBeUndefined();
    expect(tileDelta(0.65, 0.5, 20)).toEqual({ current: 0.65, previous: 0.5 });
    expect(comparable(1)).toBe(false);
    expect(comparable(20)).toBe(true);
  });
});

describe("formatting", () => {
  it("formats by Google's metric type", () => {
    expect(metricKind("bounceRate", "TYPE_FLOAT")).toBe("percent");
    expect(formatMetric(0.4321, "bounceRate", "TYPE_FLOAT", "USD")).toBe(
      "43.2%",
    );
    expect(
      formatMetric(95, "averageSessionDuration", "TYPE_SECONDS", "USD"),
    ).toBe("1m 35s");
    expect(formatMetric(3700, "x", "TYPE_SECONDS", "USD")).toBe("1h 1m");
    expect(formatMetric(1500, "x", "TYPE_MILLISECONDS", "USD")).toBe("2s");
    expect(formatMetric(null, "sessions", "TYPE_INTEGER", "USD")).toBe("—");
    expect(
      formatMetric(12, "totalRevenue", "TYPE_CURRENCY", "not-a-code"),
    ).toBe("12");
    expect(isAdditive("sessions", "TYPE_INTEGER")).toBe(true);
    expect(isAdditive("averagePurchaseRevenue", "TYPE_CURRENCY")).toBe(false);
    expect(isAdditive("sessionsPerUser", "TYPE_INTEGER")).toBe(false);
  });

  it("shows GA4 dates as dates and empty values plainly", () => {
    expect(formatDimension("date", "20261102")).toContain("2026");
    expect(formatDimension("country", "")).toBe("(empty)");
  });
});

describe("dates and requests", () => {
  const today = new Date(Date.UTC(2026, 10, 22));

  it("ends every preset yesterday", () => {
    expect(ga4PresetDates("last_7_days", today)).toEqual({
      startDate: "2026-11-15",
      endDate: "2026-11-21",
    });
    expect(ga4PresetDates("this_month", today)).toEqual({
      startDate: "2026-11-01",
      endDate: "2026-11-21",
    });
    expect(ga4PresetDates("last_month", today)).toEqual({
      startDate: "2026-10-01",
      endDate: "2026-10-31",
    });
    expect(
      ga4PresetDates("this_month", new Date(Date.UTC(2026, 10, 1))),
    ).toBeNull();
    expect(
      ga4PresetDates("last_month", new Date(Date.UTC(2026, 0, 5))),
    ).toEqual({ startDate: "2025-12-01", endDate: "2025-12-31" });
  });

  it("sorts day reports by date and drops an empty filter", () => {
    expect(
      reportRequest(
        {
          dimensions: ["date"],
          metrics: ["sessions"],
          filter: { dimension: "date", match: "contains", value: "  " },
        },
        { ascending: false },
        0,
      ),
    ).toEqual({
      dimensions: ["date"],
      metrics: ["sessions"],
      orderBy: "date",
      ascending: true,
      limit: 50,
      offset: 0,
    });
    expect(
      reportRequest(
        {
          dimensions: ["country"],
          metrics: ["sessions"],
          filter: { dimension: "country", match: "exact", value: " India " },
        },
        { orderBy: "sessions", ascending: true },
        50,
      ),
    ).toEqual({
      dimensions: ["country"],
      metrics: ["sessions"],
      filter: { dimension: "country", match: "exact", value: "India" },
      orderBy: "sessions",
      ascending: true,
      limit: 50,
      offset: 50,
    });
  });
});
