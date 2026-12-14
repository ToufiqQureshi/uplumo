import { describe, expect, it } from "vitest";
import { aiReadiness } from "./aiReadiness";

describe("AI search findings", () => {
  it("does not infer a score or pass from missing evidence", () => {
    for (const issues of [[], ["missing-title", "thin-content"]]) {
      const checks = aiReadiness(issues);
      expect(checks).toHaveLength(6);
      expect(checks.every((check) => !check.observed)).toBe(true);
      expect(checks.some((check) => "passed" in check)).toBe(false);
    }
  });

  it("puts recorded crawler blocks before optional advice and deduplicates", () => {
    const findings = aiReadiness([
      "missing-llms-txt",
      "ai-crawlers-blocked",
      "ai-crawlers-blocked",
      "ai-training-bots-blocked",
    ]).filter((check) => check.observed);
    expect(findings.map((check) => check.issue)).toEqual([
      "ai-crawlers-blocked",
      "missing-llms-txt",
    ]);
  });
});
