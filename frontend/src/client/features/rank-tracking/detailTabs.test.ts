import { describe, expect, it } from "vitest";
import {
  isKeywordTracked,
  loadButtonLabel,
  mergeDomainParams,
  parseRankTrackingTab,
  tabToSearchParam,
  trackedKeywordSet,
} from "./detailTabs";

describe("parseRankTrackingTab", () => {
  it.each([
    ["keywords", "keywords"],
    ["pages", "pages"],
    ["competitors", "competitors"],
    ["backlinks", "backlinks"],
    ["rankings", "rankings"],
    ["nope", "rankings"],
    [undefined, "rankings"],
    [42, "rankings"],
  ])("%s -> %s", (input, expected) => {
    expect(parseRankTrackingTab(input)).toBe(expected);
  });
});

describe("tabToSearchParam", () => {
  it("keeps the default tab out of the URL", () => {
    expect(tabToSearchParam("rankings")).toBeUndefined();
    expect(tabToSearchParam("pages")).toBe("pages");
  });
});

describe("tracked keywords", () => {
  const tracked = trackedKeywordSet([
    { keyword: "Seo Audit" },
    { keyword: "  café  près " },
    { keyword: "Nodex", matchCase: true },
  ]);

  it("matches like the backend: trimmed, case-insensitive, spaces kept", () => {
    expect(isKeywordTracked(tracked, "seo audit")).toBe(true);
    expect(isKeywordTracked(tracked, " SEO AUDIT ")).toBe(true);
    expect(isKeywordTracked(tracked, "CAFÉ  PRÈS")).toBe(true);
    expect(isKeywordTracked(tracked, "café près")).toBe(false);
  });

  it("does not match a different keyword or a prefix", () => {
    expect(isKeywordTracked(tracked, "seo")).toBe(false);
  });

  it("keeps a match-case keyword apart from its lowercase form", () => {
    expect(isKeywordTracked(tracked, "nodex")).toBe(false);
  });

  it("handles no rows yet", () => {
    expect(trackedKeywordSet(undefined).size).toBe(0);
    expect(isKeywordTracked(trackedKeywordSet([]), "a")).toBe(false);
  });
});

describe("loadButtonLabel", () => {
  it("shows the credits when known, nothing invented otherwise", () => {
    expect(loadButtonLabel("keywords", "10")).toBe(
      "Load keywords · ~10 credits",
    );
    expect(loadButtonLabel("pages", null)).toBe("Load pages");
  });
});

describe("mergeDomainParams", () => {
  it("sets, overrides and removes keys", () => {
    const a = mergeDomainParams({ page: 2, sort: "volume" }, { page: 3 });
    expect(a).toEqual({ page: 3, sort: "volume" });
    const b = mergeDomainParams(a, { sort: undefined, size: 100 });
    expect(b).toEqual({ page: 3, size: 100 });
    expect("sort" in b).toBe(false);
  });
});
