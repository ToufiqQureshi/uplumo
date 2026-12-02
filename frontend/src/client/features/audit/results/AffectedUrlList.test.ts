import { describe, it, expect } from "vitest";
import { formatIssueDetail, canBeEdited } from "./AffectedUrlList";
import type { AuditResultsData } from "./types";

describe("formatIssueDetail", () => {
  it("formats imagesMissingAlt and imagesTotal", () => {
    expect(formatIssueDetail("imagesMissingAlt", 2)).toBe(
      "2 images missing alt",
    );
    expect(formatIssueDetail("imagesMissingAlt", 0)).toBe(
      "0 images missing alt",
    );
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
  ) => {
    return {
      id: "page-1",
      url: "https://example.com",
      statusCode: 200,
      title: "Example Page",
      h1Count: 1,
      wordCount: 100,
      imagesMissingAlt: 0,
      imagesTotal: 5,
      responseTimeMs: 500,
      isIndexable: true,
      fetchClass: "ok" as const,
      redirectUrl: null,
      ...overrides,
    } as AuditResultsData["pages"][number];
  };

  it("returns true for indexable pages with content", () => {
    const page = createPage({ isIndexable: true, wordCount: 100 });
    expect(canBeEdited(page)).toBe(true);
  });

  it("returns false for non-indexable pages", () => {
    const page = createPage({ isIndexable: false, wordCount: 100 });
    expect(canBeEdited(page)).toBe(false);
  });

  it("returns false for pages with zero word count (JavaScript shell)", () => {
    const page = createPage({ isIndexable: true, wordCount: 0 });
    expect(canBeEdited(page)).toBe(false);
  });

  it("returns false when both conditions fail", () => {
    const page = createPage({ isIndexable: false, wordCount: 0 });
    expect(canBeEdited(page)).toBe(false);
  });
});
