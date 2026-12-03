import { describe, expect, it } from "vitest";
import {
  compareAuditResults,
  latestComparablePair,
} from "@/client/features/audit/compare";
import type {
  AuditHistory,
  AuditResultsData,
} from "@/client/features/audit/auditApi";

function results(pages: AuditResultsData["pages"]): AuditResultsData {
  return {
    audit: {
      id: "audit",
      startUrl: "https://example.com",
      status: "completed",
      pagesCrawled: pages.length,
      pagesTotal: pages.length,
      startedAt: "2026-01-01T00:00:00.000Z",
      completedAt: "2026-01-01T00:01:00.000Z",
      config: {
        maxPages: 100,
        lighthouseStrategy: "none",
        renderJavaScript: false,
      },
    },
    pages,
    issues: [],
    lighthouse: [],
  };
}

function page(url: string, title: string) {
  return {
    id: url,
    url,
    statusCode: 200,
    fetchClass: "ok" as const,
    redirectUrl: null,
    title,
    metaDescription: null,
    canonicalUrl: null,
    robotsMeta: null,
    xRobotsTag: null,
    headerCanonicalUrl: null,
    ogTitle: null,
    ogDescription: null,
    ogImage: null,
    h1Count: 1,
    h2Count: 0,
    h3Count: 0,
    h4Count: 0,
    h5Count: 0,
    h6Count: 0,
    headingOrder: [],
    wordCount: 10,
    contentHash: null,
    imagesTotal: 0,
    imagesMissingAlt: 0,
    images: [],
    internalLinkCount: 0,
    externalLinkCount: 0,
    hasStructuredData: false,
    hreflangTags: [],
    isIndexable: true,
    crawlDepth: 0,
    inSitemap: true,
    responseTimeMs: 20,
  };
}

function auditItem(id: string, startUrl: string): AuditHistory[number] {
  return {
    id,
    startUrl,
    status: "completed",
    pagesCrawled: 1,
    pagesTotal: 1,
    ranLighthouse: false,
    startedAt: "2026-01-01T00:00:00.000Z",
    completedAt: "2026-01-01T00:01:00.000Z",
  };
}

describe("compareAuditResults", () => {
  it("matches trailing-slash URL variants and reports page and issue deltas", () => {
    const before = results([page("https://example.com/about/", "About")]);
    const after = results([
      page("https://example.com/about", "About us"),
      page("https://example.com/contact", "Contact"),
    ]);
    after.issues = [
      {
        id: "issue-1",
        pageId: null,
        pageUrl: "https://example.com/contact",
        issueType: "missing-title",
        severity: "warning",
        detailsJson: null,
      },
    ];

    const diff = compareAuditResults(before, after);
    expect(diff.changes).toEqual([
      {
        url: "https://example.com/about",
        field: "Title",
        before: "About",
        after: "About us",
      },
    ]);
    expect(diff.addedPages).toBe(1);
    expect(diff.removedPages).toBe(0);
    expect(diff.issueDelta).toBe(1);
  });

  it("counts pages missing from the latest crawl without labeling them as removed content", () => {
    const diff = compareAuditResults(
      results([page("https://example.com/old", "Old")]),
      results([]),
    );
    expect(diff.removedPages).toBe(1);
    expect(diff.changes).toEqual([]);
  });

  it("detects when audit settings differ", () => {
    const before = results([]);
    const after = results([]);
    after.audit.config.renderJavaScript = !after.audit.config.renderJavaScript;

    const diff = compareAuditResults(before, after);
    expect(diff.settingsDifferent).toBe(true);
  });

  it("detects when audit settings are the same", () => {
    const before = results([]);
    const after = results([]);

    const diff = compareAuditResults(before, after);
    expect(diff.settingsDifferent).toBe(false);
  });

  it("calculates issue type changes", () => {
    const before = results([]);
    before.issues = [
      {
        id: "i1",
        pageId: null,
        pageUrl: "https://example.com",
        issueType: "missing-title",
        severity: "warning",
        detailsJson: null,
      },
      {
        id: "i2",
        pageId: null,
        pageUrl: "https://example.com",
        issueType: "missing-title",
        severity: "warning",
        detailsJson: null,
      },
    ];

    const after = results([]);
    after.issues = [
      {
        id: "i3",
        pageId: null,
        pageUrl: "https://example.com",
        issueType: "missing-title",
        severity: "warning",
        detailsJson: null,
      },
      {
        id: "i4",
        pageId: null,
        pageUrl: "https://example.com",
        issueType: "missing-meta",
        severity: "warning",
        detailsJson: null,
      },
    ];

    const diff = compareAuditResults(before, after);
    expect(diff.issueTypeChanges).toContainEqual({
      type: "missing-title",
      added: 0,
      removed: 1,
    });
    expect(diff.issueTypeChanges).toContainEqual({
      type: "missing-meta",
      added: 1,
      removed: 0,
    });
  });
  it("finds the latest matching pair when a newer crawl used another start URL", () => {
    const pair = latestComparablePair([
      auditItem("latest-other", "https://other.example/"),
      auditItem("newer-example", "https://example.com/"),
      auditItem("older-example", "https://example.com"),
    ]);
    expect(pair.map((audit) => audit.id)).toEqual([
      "newer-example",
      "older-example",
    ]);
  });

  it("selects the most recent pair for each domain and prefers project domain match", () => {
    // This matches the bug scenario: before Dec2 existed, it was comparing caliwmace.pl Nov9→Nov10
    // instead of uplumo.com Oct29→Nov21
    const pair = latestComparablePair(
      [
        auditItem("dec2", "https://uplumo.com/"),
        auditItem("nov21", "https://uplumo.com/"),
        auditItem("nov10", "https://caliwmace.pl/"),
        auditItem("nov9", "https://caliwmace.pl/"),
        auditItem("oct29-1", "https://uplumo.com/"),
        auditItem("oct29-2", "https://uplumo.com/"),
      ],
      "uplumo.com",
    );
    // Should return the two most recent uplumo.com audits
    expect(pair.map((audit) => audit.id)).toEqual(["dec2", "nov21"]);
  });

  it("falls back to any domain pair if project domain has fewer than 2 audits", () => {
    const pair = latestComparablePair(
      [
        auditItem("only-one", "https://uplumo.com/"),
        auditItem("other-2", "https://other.example/"),
        auditItem("other-1", "https://other.example/"),
      ],
      "uplumo.com",
    );
    // Should return the other.example pair since uplumo.com has only 1
    expect(pair.map((audit) => audit.id)).toEqual(["other-2", "other-1"]);
  });

  it("filters out incomplete audits", () => {
    const pair = latestComparablePair([
      { ...auditItem("running", "https://example.com/"), status: "running" },
      auditItem("completed-2", "https://example.com/"),
      auditItem("completed-1", "https://example.com/"),
    ]);
    expect(pair.map((audit) => audit.id)).toEqual([
      "completed-2",
      "completed-1",
    ]);
  });

  it("returns empty array if less than 2 completed audits with same start URL", () => {
    const pair = latestComparablePair([
      auditItem("only-one", "https://example.com/"),
      auditItem("other", "https://other.example/"),
    ]);
    expect(pair).toEqual([]);
  });
});
