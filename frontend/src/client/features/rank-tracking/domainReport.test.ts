import { describe, expect, it } from "vitest";
import type { DomainReport } from "./domainReportApi";
import {
  hasNoRankings,
  monthLabel,
  summarizeTrend,
  untrackedKeywords,
} from "./domainReport";

const month = (m: string, traffic: number, keywords: number) => ({
  month: m,
  keywords,
  top3: 0,
  top10: 0,
  traffic,
  lost: 0,
});

describe("summarizeTrend", () => {
  it("is null without history", () => {
    expect(summarizeTrend(null)).toBeNull();
    expect(summarizeTrend([])).toBeNull();
  });

  it("compares the last month with the one before", () => {
    const s = summarizeTrend([
      month("2026-09", 12080, 88),
      month("2026-10", 14528, 87),
      month("2026-11", 2640, 63),
    ]);
    expect(s?.last.month).toBe("2026-11");
    expect(s?.trafficChange).toBe(-82);
    expect(s?.keywordsChange).toBe(-24);
  });

  it("has no change for one month or a zero base", () => {
    expect(summarizeTrend([month("2026-11", 10, 1)])?.trafficChange).toBeNull();
    expect(
      summarizeTrend([month("2026-10", 0, 0), month("2026-11", 10, 1)])
        ?.trafficChange,
    ).toBeNull();
  });
});

const reportWith = (keywords: string[] | null): DomainReport => ({
  domain: "example.com",
  locationCode: 2840,
  languageCode: "en",
  totalKeywords: null,
  keywords:
    keywords?.map((keyword) => ({
      keyword,
      searchVolume: null,
      position: null,
      url: "",
      change: "",
      traffic: null,
      mapPack: null,
      aiOverview: false,
    })) ?? null,
  trend: null,
  competitors: null,
  errors: [],
  noData: false,
});

describe("hasNoRankings", () => {
  it("is true for a flagged or an all-zero report", () => {
    expect(hasNoRankings({ ...reportWith([]), noData: true })).toBe(true);
    expect(
      hasNoRankings({ ...reportWith([]), trend: [month("2026-11", 0, 0)] }),
    ).toBe(true);
    expect(
      hasNoRankings({ ...reportWith([]), trend: [month("2026-11", 5, 3)] }),
    ).toBe(false);
    expect(hasNoRankings(reportWith(["a"]))).toBe(false);
    expect(
      hasNoRankings({
        ...reportWith(null),
        errors: ["keywords did not load", "history did not load"],
      }),
    ).toBe(false);
  });
});

describe("untrackedKeywords", () => {
  it("leaves out tracked keywords, ignoring case", () => {
    const report = reportWith([
      "Hotel Shalimar",
      "café mumbai",
      "kemps corner hotel",
    ]);
    expect(
      untrackedKeywords(report, new Set(["hotel shalimar", "café mumbai"])),
    ).toEqual(["kemps corner hotel"]);
    expect(untrackedKeywords(reportWith(null), new Set())).toEqual([]);
  });
});

describe("monthLabel", () => {
  it("formats a month and keeps bad input", () => {
    expect(monthLabel("2026-11")).toMatch(/2026/);
    expect(monthLabel("bad")).toBe("bad");
  });
});
