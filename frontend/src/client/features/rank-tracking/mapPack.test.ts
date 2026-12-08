import { describe, expect, it } from "vitest";
import type { RankTrackingMapPack } from "@/types/schemas/rank-tracking";
import { mapPackLabel, mapPackTitle } from "./mapPack";

const pack = (
  over: Partial<RankTrackingMapPack> = {},
): RankTrackingMapPack => ({
  position: 2,
  title: "The Shalimar Hotel",
  rating: 4.1,
  reviews: 3100,
  entries: [
    {
      rank: 1,
      title: "Café Zürich",
      domain: "a.com",
      rating: 4.5,
      reviews: 12,
    },
    { rank: 2, title: "The Shalimar Hotel", domain: "example.com" },
    { rank: 3, title: "No site" },
  ],
  ...over,
});

describe("mapPackLabel", () => {
  it("shows position, rating and reviews when the target is in the pack", () => {
    expect(mapPackLabel(pack())).toBe("#2 · 4.1★ (3,100)");
  });

  it("drops the rating parts that are missing", () => {
    expect(mapPackLabel(pack({ rating: null, reviews: null }))).toBe("#2");
    expect(mapPackLabel(pack({ rating: undefined, reviews: 5 }))).toBe(
      "#2 · (5)",
    );
  });

  it("says Not in Maps when the pack has no target", () => {
    expect(mapPackLabel(pack({ position: null }))).toBe("Not in Maps");
  });

  it("is null when the SERP had no pack", () => {
    expect(mapPackLabel(null)).toBeNull();
    expect(mapPackLabel(undefined)).toBeNull();
  });
});

describe("mapPackTitle", () => {
  it("lists every entry, skipping missing details", () => {
    expect(mapPackTitle(pack())).toBe(
      "1. Café Zürich · 4.5★ (12) · a.com\n2. The Shalimar Hotel · example.com\n3. No site",
    );
  });

  it("is undefined without a pack or entries", () => {
    expect(mapPackTitle(null)).toBeUndefined();
    expect(mapPackTitle(pack({ entries: [] }))).toBeUndefined();
  });
});
