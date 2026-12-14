import { describe, expect, it } from "vitest";
import {
  emptyValues,
  googleDate,
  lines,
  scheduleDays,
  stepErrors,
  type WizardValues,
} from "./wizardRules";

const good: WizardValues = {
  name: "Search pilot",
  landingPage: "https://example.com/contact",
  conversionAction: "customers/1234567890/conversionActions/456",
  locationId: "2840",
  languageId: "1000",
  keywords: "accounting service\nbookkeeping",
  headlines: "Local accounting\nGet a quote\nBook a call",
  descriptions: "Talk to an accountant.\nChoose a time that works.",
  budget: "140",
  maxCPC: "1.5",
  start: "2030-01-01T10:00",
  end: "2030-01-15T10:00",
  declaration: true,
};

describe("wizard steps", () => {
  it("lets a complete campaign through every step", () => {
    for (const step of [
      "goal",
      "place",
      "keywords",
      "ad",
      "budget",
      "review",
    ] as const)
      expect(stepErrors(step, good)).toEqual([]);
  });

  it("blocks every empty step with a plain reason", () => {
    expect(stepErrors("goal", emptyValues)).toHaveLength(3);
    expect(stepErrors("place", emptyValues)).toHaveLength(2);
    expect(stepErrors("keywords", emptyValues)).toHaveLength(1);
    expect(stepErrors("ad", emptyValues)).toHaveLength(2);
    expect(stepErrors("budget", emptyValues).length).toBeGreaterThanOrEqual(3);
    expect(stepErrors("review", emptyValues)).toHaveLength(1);
  });

  it("wants an https landing page", () => {
    expect(
      stepErrors("goal", { ...good, landingPage: "http://example.com" }),
    ).not.toEqual([]);
    expect(
      stepErrors("goal", { ...good, landingPage: "example.com" }),
    ).not.toEqual([]);
  });

  it("counts ad text limits per line, in characters", () => {
    const long = "x".repeat(31);
    expect(
      stepErrors("ad", { ...good, headlines: `${long}\nb\nc` }),
    ).toHaveLength(1);
    expect(stepErrors("ad", { ...good, headlines: "a\nb" })).toHaveLength(1);
    expect(
      stepErrors("ad", { ...good, headlines: "x".repeat(30) + "\nb\nc" }),
    ).toEqual([]);
    expect(
      stepErrors("ad", { ...good, descriptions: "y".repeat(91) + "\nz" }),
    ).toHaveLength(1);
    expect(
      stepErrors("ad", { ...good, descriptions: "a\nb\nc\nd\ne" }),
    ).toHaveLength(1);
    // Unicode counts as characters, not bytes.
    expect(
      stepErrors("ad", { ...good, headlines: "é".repeat(30) + "\nb\nc" }),
    ).toEqual([]);
  });

  it("rejects repeated keywords and headlines in any case", () => {
    expect(
      stepErrors("keywords", { ...good, keywords: "Boots\nboots" }),
    ).toHaveLength(1);
    expect(
      stepErrors("ad", { ...good, headlines: "A line\na LINE\nthird" }),
    ).toHaveLength(1);
  });

  it("checks the budget, the click price and the length of the run", () => {
    expect(stepErrors("budget", { ...good, budget: "0" })).not.toEqual([]);
    expect(stepErrors("budget", { ...good, budget: "ten" })).not.toEqual([]);
    expect(stepErrors("budget", { ...good, maxCPC: "141" })).toHaveLength(1);
    expect(
      stepErrors("budget", { ...good, end: "2030-01-03T10:00" }),
    ).toHaveLength(1);
    expect(
      stepErrors("budget", { ...good, end: "2030-04-30T10:00" }),
    ).toHaveLength(1);
    expect(stepErrors("budget", { ...good, end: "2030-01-04T10:00" })).toEqual(
      [],
    );
  });

  it("needs the political advertising confirmation before saving", () => {
    expect(stepErrors("review", { ...good, declaration: false })).toHaveLength(
      1,
    );
  });
});

describe("wizard helpers", () => {
  it("reads one entry per non-empty line", () => {
    expect(lines(" a \n\n b\n")).toEqual(["a", "b"]);
  });
  it("writes dates the way Google wants them", () => {
    expect(googleDate("2030-01-01T10:00")).toBe("2030-01-01 10:00:00");
  });
  it("measures the run in days and rejects unreadable dates", () => {
    expect(scheduleDays("2030-01-01T10:00", "2030-01-15T10:00")).toBe(14);
    expect(scheduleDays("", "2030-01-15T10:00")).toBeNull();
  });
});
