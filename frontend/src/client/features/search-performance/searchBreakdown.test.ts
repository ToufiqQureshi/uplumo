import { describe, expect, it } from "vitest";
import {
  brandShareLine,
  humanizeKey,
  shareOf,
  type BreakdownRow,
} from "@/client/features/search-performance/searchBreakdown";

const row = (key: string, clicks: number): BreakdownRow => ({
  key,
  clicks,
  impressions: clicks * 10,
  ctr: 0.1,
  position: 3,
  previous: null,
});

describe("brandShareLine", () => {
  it("states the branded share of clicks in plain words", () => {
    expect(brandShareLine([row("BRANDED", 62), row("NON_BRANDED", 38)])).toBe(
      "62% of your clicks come from people already searching for your brand.",
    );
  });

  it("rounds and handles a single branded row", () => {
    expect(brandShareLine([row("BRANDED", 1), row("NON_BRANDED", 2)])).toMatch(
      /^33%/,
    );
    expect(brandShareLine([row("BRANDED", 5)])).toMatch(/^100%/);
  });

  it.each([
    ["no rows", []],
    ["no branded row", [row("NON_BRANDED", 10)]],
    ["no clicks at all", [row("BRANDED", 0), row("NON_BRANDED", 0)]],
  ])("says nothing for %s", (_name, rows) => {
    expect(brandShareLine(rows)).toBeNull();
  });
});

describe("humanizeKey", () => {
  it.each([
    ["AMP_BLUE_LINK", "AMP blue link"],
    ["RICHCARD", "Richcard"],
    ["richCard", "Rich card"],
    ["VIDEO", "Video"],
    ["FAQ_RICH_RESULT", "FAQ rich result"],
    ["", ""],
    ["über_Ärger", "Über ärger"],
  ])("%s -> %s", (input, expected) => {
    expect(humanizeKey(input)).toBe(expected);
  });
});

describe("shareOf", () => {
  it("rounds a share and returns null without a total", () => {
    expect(shareOf(1, 3)).toBe(33);
    expect(shareOf(5, 0)).toBeNull();
  });
});
