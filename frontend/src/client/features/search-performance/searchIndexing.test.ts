import { describe, expect, it } from "vitest";
import {
  coverageAdvice,
  groupByCoverage,
  indexingSummary,
  propertyCovers,
  searchConsoleLinks,
  sitemapInputError,
} from "@/client/features/search-performance/searchIndexing";
import type {
  IndexingPage,
  PageInspection,
} from "@/client/features/search-performance/searchPerformanceApi";

function inspection(coverageState: string): PageInspection {
  return {
    verdict: "NEUTRAL",
    coverageState,
    lastCrawlTime: "",
    googleCanonical: "",
    userCanonical: "",
    robotsTxtState: "",
    indexingState: "",
    pageFetchState: "",
    mobileUsability: "",
    richResults: "",
    inspectionResultLink: "",
    inspectedAt: "",
  };
}

function page(url: string, state?: string): IndexingPage {
  return {
    url,
    seenInGoogle: false,
    impressions: 0,
    clicks: 0,
    ...(state === undefined ? {} : { inspection: inspection(state) }),
  };
}

describe("indexingSummary", () => {
  it("states the sitemap size, what Google showed and what never appeared", () => {
    expect(
      indexingSummary({
        counts: { inSitemap: 33, seen: 6, notSeen: 27 },
        urlsTruncated: false,
      }),
    ).toBe(
      "33 pages in your sitemap · Google showed 6 of them in the last 3 months · 27 never appeared.",
    );
  });

  it("has no summary without a sitemap, so the tab can say so", () => {
    expect(
      indexingSummary({
        counts: { inSitemap: 0, seen: 0, notSeen: 0 },
        urlsTruncated: false,
      }),
    ).toBeNull();
  });

  it.each([
    [
      { inSitemap: 1, seen: 1, notSeen: 0 },
      "1 page in your sitemap · Google showed 1 of them in the last 3 months · every one appeared.",
    ],
    [
      { inSitemap: 5, seen: 0, notSeen: 5 },
      "5 pages in your sitemap · Google showed none of them in the last 3 months · 5 never appeared.",
    ],
    [
      { inSitemap: 12_345, seen: 1_000, notSeen: 11_345 },
      "12,345 pages in your sitemap · Google showed 1,000 of them in the last 3 months · 11,345 never appeared.",
    ],
  ])("handles %o", (counts, expected) => {
    expect(indexingSummary({ counts, urlsTruncated: false })).toBe(expected);
  });

  it("says when only the first pages were read", () => {
    expect(
      indexingSummary({
        counts: { inSitemap: 5000, seen: 10, notSeen: 4990 },
        urlsTruncated: true,
      }),
    ).toMatch(/^The first 5,000 pages of your sitemaps/);
  });
});

describe("groupByCoverage", () => {
  it("groups checked pages by Google's coverage state, biggest first, and skips unchecked ones", () => {
    const groups = groupByCoverage([
      page("https://a.test/1", "Crawled - currently not indexed"),
      page("https://a.test/2", "Redirect error"),
      page("https://a.test/3", "Crawled - currently not indexed"),
      page("https://a.test/4"),
    ]);
    expect(groups.map((group) => [group.state, group.pages.length])).toEqual([
      ["Crawled - currently not indexed", 2],
      ["Redirect error", 1],
    ]);
    expect(groups[0]?.advice).toBe(
      coverageAdvice("Crawled - currently not indexed"),
    );
  });

  it("returns nothing before any check", () => {
    expect(groupByCoverage([page("https://a.test/1")])).toEqual([]);
  });

  it("names an empty answer instead of hiding the page", () => {
    expect(groupByCoverage([page("https://a.test/1", "")])[0]?.state).toBe(
      "No answer from Google",
    );
  });

  it("uses the generic advice for a state it has no text for", () => {
    expect(coverageAdvice("Some new Google state")).toBe(
      "Open it in Google to see the full reason.",
    );
    expect(coverageAdvice("Redirect error")).not.toBe(
      coverageAdvice("Some new Google state"),
    );
    const [group] = groupByCoverage([
      page("https://a.test/1", "Brand new state"),
    ]);
    expect(group?.advice).toBe("Open it in Google to see the full reason.");
  });
});

describe("searchConsoleLinks", () => {
  it("builds the seven reports for a domain property", () => {
    const links = searchConsoleLinks("sc-domain:example.com");
    expect(links.map((link) => link.label)).toEqual([
      "Page indexing",
      "Removals",
      "Manual actions",
      "Security issues",
      "Core Web Vitals",
      "Links",
      "Generative AI report",
    ]);
    expect(links[4]?.section).toBe("core-web-vitals");
    expect(links[0]?.href).toBe(
      "https://search.google.com/search-console/index?resource_id=sc-domain%3Aexample.com",
    );
    expect(links[6]?.href).toBe(
      "https://search.google.com/search-console/performance/search-analytics/ai?resource_id=sc-domain%3Aexample.com",
    );
  });

  it("encodes a URL-prefix property", () => {
    expect(searchConsoleLinks("https://example.com/blog/")[3]?.href).toBe(
      "https://search.google.com/search-console/security-issues?resource_id=https%3A%2F%2Fexample.com%2Fblog%2F",
    );
  });
});

describe("sitemap address check", () => {
  it.each([
    ["sc-domain:example.com", "https://example.com/sitemap.xml", true],
    ["sc-domain:example.com", "http://blog.example.com/s.xml", true],
    ["sc-domain:example.com", "https://notexample.com/s.xml", false],
    ["sc-domain:example.com", "https://example.com.evil.test/s.xml", false],
    ["https://example.com/", "https://example.com/sitemap.xml", true],
    ["https://example.com/", "https://www.example.com/sitemap.xml", false],
    ["https://example.com/", "http://example.com/sitemap.xml", false],
    ["https://example.com/blog/", "https://example.com/blog/s.xml", true],
    ["https://example.com/blog/", "https://example.com/s.xml", false],
    ["https://example.com/", "https://user:pw@example.com/s.xml", false],
    ["https://example.com/", "ftp://example.com/s.xml", false],
    ["https://example.com/", "/sitemap.xml", false],
    ["https://example.com/", `https://example.com/${"a".repeat(2100)}`, false],
  ])("%s covers %s: %s", (property, address, expected) => {
    expect(propertyCovers(property, address)).toBe(expected);
  });

  it("explains an empty or foreign address and lets a good one through", () => {
    expect(sitemapInputError("  ", "sc-domain:example.com")).toMatch(/Enter/);
    expect(
      sitemapInputError("https://other.test/s.xml", "sc-domain:example.com"),
    ).toMatch(/must be on the website/);
    expect(
      sitemapInputError(" https://example.com/s.xml ", "sc-domain:example.com"),
    ).toBeNull();
  });
});
