import { describe, expect, it } from "vitest";
import type {
  RankTrackingAIOverview,
  RankTrackingDeviceResult,
  RankTrackingRow,
} from "@/types/schemas/rank-tracking";
import { aiOverviewTitle, summarizeAIOverviews } from "./aiOverview";

const device = (
  aiOverview?: RankTrackingAIOverview | null,
): RankTrackingDeviceResult => ({
  position: null,
  previousPosition: null,
  rankingUrl: null,
  serpFeatures: aiOverview ? ["ai_overview"] : [],
  aiOverview,
});

const row = (
  id: string,
  desktop?: RankTrackingAIOverview | null,
  mobile?: RankTrackingAIOverview | null,
): RankTrackingRow => ({
  trackingKeywordId: id,
  keyword: id,
  matchCase: false,
  searchVolume: null,
  keywordDifficulty: null,
  cpc: null,
  desktop: device(desktop),
  mobile: device(mobile),
});

const src = (domain: string, title = "") => ({
  domain,
  url: `https://${domain}/`,
  title,
});

describe("summarizeAIOverviews", () => {
  it("is empty when no row has an overview, old rows included", () => {
    expect(summarizeAIOverviews([], "desktop", "example.com")).toEqual({
      shown: 0,
      read: 0,
      cited: 0,
      topSources: [],
    });
    expect(
      summarizeAIOverviews([row("a"), row("b", null)], "desktop", "example.com")
        .shown,
    ).toBe(0);
  });

  it("counts overviews and citations for the chosen device only", () => {
    const rows = [
      row("a", { cited: true, sources: [src("example.com")] }, null),
      row("b", { cited: false, sources: [src("rival.com")] }),
      row("c", null, { cited: true, sources: [src("example.com")] }),
    ];
    expect(summarizeAIOverviews(rows, "desktop", "example.com")).toMatchObject({
      shown: 2,
      read: 2,
      cited: 1,
    });
    expect(summarizeAIOverviews(rows, "mobile", "example.com")).toMatchObject({
      shown: 1,
      cited: 1,
    });
  });

  it("ranks other cited sites by keywords, once per keyword, without the target or its subdomains", () => {
    const rows = [
      row("a", {
        cited: true,
        sources: [
          src("Blog.Example.com"),
          src("b.com"),
          src("b.com"),
          src("a.com"),
        ],
      }),
      row("b", {
        cited: false,
        sources: [src("b.com"), src("c.com"), src("d.com")],
      }),
      row("c", { cited: false, sources: [src("notexample.com")] }),
    ];
    expect(
      summarizeAIOverviews(rows, "desktop", "EXAMPLE.com").topSources,
    ).toEqual([
      { domain: "b.com", keywords: 2 },
      { domain: "a.com", keywords: 1 },
      { domain: "c.com", keywords: 1 },
    ]);
  });

  it("counts an overview with unreadable sources as shown, not as not cited", () => {
    const unread = row("u");
    unread.desktop.serpFeatures = ["ai_overview", "organic"];
    const rows = [
      unread,
      row("a", { cited: false, sources: [src("rival.com")] }),
    ];
    expect(summarizeAIOverviews(rows, "desktop", "example.com")).toMatchObject({
      shown: 2,
      read: 1,
      cited: 0,
    });
  });
});

describe("aiOverviewTitle", () => {
  it("names whether the site is cited and lists the sources", () => {
    expect(
      aiOverviewTitle({ cited: true, citedListing: true, sources: [] }),
    ).toBe("Google's AI Overview cites your Google Maps listing");
    expect(aiOverviewTitle({ cited: false, sources: [] })).toBe(
      "Google's AI Overview does not cite your site",
    );
    expect(
      aiOverviewTitle({
        cited: true,
        sources: [src("example.com", "Guide — ünïcode"), src("b.com")],
      }),
    ).toBe(
      "Google's AI Overview cites your site. It cites:\n• example.com — Guide — ünïcode\n• b.com",
    );
  });
});
