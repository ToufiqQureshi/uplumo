import { describe, expect, it } from "vitest";
import type { Finding, Report } from "./growmyAgentApi";
import { ageLabel, findingLines, missedAudit, ownSitePath } from "./growmyView";

const finding: Finding = {
  group: "action",
  kind: "k",
  title: "t",
  detail: "Several pages compete.",
  path: "",
  why: "Google splits clicks.",
  next: "Pick one page.",
};

const report = (
  generatedAt: string,
  auditAt: string | null = null,
): Report => ({
  week: "2026-W50",
  generatedAt,
  periodStart: "2026-11-11",
  periodEnd: "2026-12-08",
  headline: "h",
  summary: "s",
  numbers: [],
  findings: [],
  trend: [],
  audit: auditAt
    ? { completedAt: auditAt, pages: 10, critical: 0, issues: [] }
    : null,
});

describe("findingLines", () => {
  it("drops the detail when GrowMy explained why", () => {
    expect(findingLines(finding)).toEqual({
      detail: "",
      why: "Google splits clicks.",
      next: "Pick one page.",
    });
  });
  it("keeps the detail without a why", () => {
    expect(findingLines({ ...finding, why: "" }).detail).toBe(
      "Several pages compete.",
    );
  });
});

describe("missedAudit", () => {
  const written = "2026-12-11T11:27:00Z";
  it.each([
    ["no audit at all", report(written), null, null],
    [
      "audit after a report without one",
      report(written),
      "2026-12-12T06:09:00Z",
      "2026-12-12T06:09:00Z",
    ],
    ["audit before the report", report(written), "2026-12-10T06:00:00Z", null],
    [
      "the audit the report read",
      report(written, "2026-12-12T06:09:00Z"),
      "2026-12-12T06:09:00Z",
      null,
    ],
    [
      "a newer audit than the report read",
      report(written, "2026-12-01T00:00:00Z"),
      "2026-12-12T06:09:00Z",
      "2026-12-12T06:09:00Z",
    ],
  ])("%s", (_name, r, latest, want) => {
    expect(missedAudit(r, latest)).toBe(want);
  });
});

// Local times, so the test reads the same in every time zone.
const at = (day: number, hour: number) =>
  new Date(2026, 11, day, hour, 0).toISOString();

describe("ageLabel", () => {
  const now = new Date(2026, 11, 17, 10, 0);
  it.each([
    [at(17, 8), "today"],
    [at(16, 8), "yesterday"],
    // Seen live 18 Dec 2026: written the evening before read "today".
    [at(16, 23), "yesterday"],
    [at(12, 11), "5 days ago"],
    [at(18, 8), "today"],
  ])("%s -> %s", (iso, want) => {
    expect(ageLabel(iso, now)).toBe(want);
  });
});

describe("ownSitePath", () => {
  it.each([
    ["https://acme.com/free-seo-audit", "acme.com", "/free-seo-audit"],
    ["https://www.acme.com/", "acme.com", "/"],
    ["https://acme.com/pricing?x=1", "https://www.acme.com", "/pricing?x=1"],
    ["https://acme.com/caf%C3%A9", "acme.com", "/café"],
    ["https://other.com/a", "acme.com", null],
    ["https://acme.com.evil.io/a", "acme.com", null],
    ["/p/1/audit", "acme.com", null],
    ["https://acme.com/a", null, null],
    ["https://acme.com/a", "", null],
    ["http://[bad", "acme.com", null],
    [undefined, "acme.com", null],
  ])("%s on %s", (href, domain, want) => {
    expect(ownSitePath(href, domain)).toBe(want);
  });
});
