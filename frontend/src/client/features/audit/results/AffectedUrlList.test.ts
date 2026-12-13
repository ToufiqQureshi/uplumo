import { describe, it, expect } from "vitest";
import {
  formatIssueDetail,
  formatIssueDetails,
  canBeEdited,
  fixedByEditingPage,
} from "./AffectedUrlList";
import type { AuditResultsData } from "./types";
import { auditPageSchema } from "@/client/features/audit/auditApi";

describe("formatIssueDetail", () => {
  it("formats imagesMissingAlt and imagesTotal", () => {
    expect(formatIssueDetail("imagesMissingAlt", 2)).toBe(
      "2 images missing alt",
    );
    expect(formatIssueDetail("imagesMissingAlt", 0)).toBe(
      "0 images missing alt",
    );
  });

  it("formats Core Web Vitals details", () => {
    expect(formatIssueDetail("device", "mobile")).toBe("Mobile");
    expect(formatIssueDetail("lcpMs", 4111.209255963038)).toBe("LCP 4.1 s");
    expect(formatIssueDetail("cls", 0.2345)).toBe("CLS 0.23");
    expect(formatIssueDetail("inpMs", 349.6)).toBe("INP 350 ms");
  });

  it("formats imagesTotal", () => {
    expect(formatIssueDetail("imagesTotal", 5)).toBe("5 total images");
  });

  it("formats wordCount", () => {
    expect(formatIssueDetail("wordCount", 0)).toBe("0 words");
    expect(formatIssueDetail("wordCount", 1)).toBe("1 word");
    expect(formatIssueDetail("wordCount", 100)).toBe("100 words");
  });

  it("formats count", () => {
    expect(formatIssueDetail("count", 4)).toBe("4 items");
  });

  it("formats length", () => {
    expect(formatIssueDetail("length", 65)).toBe("65 characters");
  });

  it("formats xRobotsTag", () => {
    expect(formatIssueDetail("xRobotsTag", "noindex")).toBe(
      "X-Robots-Tag: noindex",
    );
  });

  it("formats crawlers", () => {
    expect(formatIssueDetail("crawlers", "Googlebot, Bingbot")).toBe(
      "Crawlers: Googlebot, Bingbot",
    );
  });

  it("humanizes unknown camelCase keys", () => {
    expect(formatIssueDetail("someUnknownKey", "value")).toBe(
      "Some unknown key: value",
    );
  });

  it("handles arrays by joining", () => {
    expect(formatIssueDetail("hops", ["a", "b", "c"])).toBe("a → b → c");
    expect(formatIssueDetail("somelist", ["a", "b"])).toBe("a, b");
  });
});

describe("canBeEdited", () => {
  const createPage = (
    overrides: Partial<AuditResultsData["pages"][number]> = {},
  ): AuditResultsData["pages"][number] => {
    return auditPageSchema.parse({
      id: "page-1",
      url: "https://example.com",
      statusCode: 200,
      title: "Example Page",
      h1Count: 1,
      h2Count: 0,
      h3Count: 0,
      h4Count: 0,
      h5Count: 0,
      h6Count: 0,
      headingOrder: [],
      wordCount: 100,
      imagesMissingAlt: 0,
      imagesTotal: 5,
      images: [],
      internalLinkCount: 0,
      externalLinkCount: 0,
      hasStructuredData: false,
      hreflangTags: [],
      isIndexable: true,
      inSitemap: false,
      fetchClass: "ok" as const,
      redirectUrl: null,
      metaDescription: null,
      canonicalUrl: null,
      robotsMeta: null,
      xRobotsTag: null,
      headerCanonicalUrl: null,
      ogTitle: null,
      ogDescription: null,
      ogImage: null,
      contentHash: null,
      crawlDepth: null,
      responseTimeMs: 500,
      ...overrides,
    });
  };

  it("returns true for indexable pages with words", () => {
    const page = createPage({ isIndexable: true, wordCount: 100 });
    expect(canBeEdited(page)).toBe(true);
  });

  it("returns false for indexable pages with zero word count", () => {
    const page = createPage({ isIndexable: true, wordCount: 0 });
    expect(canBeEdited(page)).toBe(false);
  });

  it("returns false for non-indexable pages", () => {
    const page = createPage({ isIndexable: false, wordCount: 100 });
    expect(canBeEdited(page)).toBe(false);
  });

  it("returns false for non-indexable pages regardless of word count", () => {
    const page = createPage({ isIndexable: false, wordCount: 0 });
    expect(canBeEdited(page)).toBe(false);
  });
});

describe("formatIssueDetails", () => {
  it("words the evidence of the site-wide checks", () => {
    expect(
      formatIssueDetails({
        siteWide: true,
        url: "https://www.shop.example/",
        statusCode: 200,
        shouldRedirectTo: "https://shop.example/",
      }),
    ).toEqual([
      "Opens at: https://www.shop.example/",
      "HTTP 200",
      "Should redirect to: https://shop.example/",
    ]);
  });

  it("words duplicates, heading jumps and missing alt text", () => {
    expect(
      formatIssueDetails({
        groupSize: 3,
        otherUrls: ["https://shop.example/b", "https://shop.example/c"],
        shared: "Rooms – Shalimar",
        jump: "H2 → H4",
        images: ["/a.jpg"],
        examples: [],
        title: "Héllo wörld",
      }),
    ).toEqual([
      "3 pages share it",
      "Same as: https://shop.example/b, https://shop.example/c",
      "Shared text: “Rooms – Shalimar”",
      "Heading jump: H2 → H4",
      "Images: /a.jpg",
      "Title: “Héllo wörld”",
    ]);
  });

  it("counts missing pages without a checked total", () => {
    expect(formatIssueDetails({ pagesWithout: 1, inSitemap: true })).toEqual([
      "Missing on 1 page",
      "Listed in the sitemap",
    ]);
  });
});

describe("fixedByEditingPage", () => {
  it("offers the editor for page issues, not for site-wide settings", () => {
    expect(fixedByEditingPage({ detailsJson: null })).toBe(true);
    expect(fixedByEditingPage({ detailsJson: '{"length":72}' })).toBe(true);
    expect(fixedByEditingPage({ detailsJson: '{"siteWide":true}' })).toBe(
      false,
    );
    expect(fixedByEditingPage({ detailsJson: '{"siteWide":false}' })).toBe(
      true,
    );
  });
});
