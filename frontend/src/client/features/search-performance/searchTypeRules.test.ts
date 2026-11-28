import { describe, expect, it } from "vitest";
import {
  resolveTab,
  searchTypeHasDevices,
  searchTypeHasPosition,
  searchTypeHasQueries,
  visibleTabs,
} from "@/client/features/search-performance/searchTypeRules";
import { GSC_SEARCH_TYPES } from "@/types/schemas/search-performance";

describe("search type rules", () => {
  it.each([
    ["web", true, true],
    ["image", true, true],
    ["video", true, true],
    ["news", true, true],
    ["webMultimodal", false, true],
    ["discover", false, false],
    ["googleNews", false, false],
  ] as const)(
    "%s has keywords %s and position %s",
    (type, queries, position) => {
      expect(searchTypeHasQueries(type)).toBe(queries);
      expect(searchTypeHasPosition(type)).toBe(position);
    },
  );

  it("offers every search type of the schema, including the three new ones", () => {
    expect(GSC_SEARCH_TYPES).toEqual(
      expect.arrayContaining(["discover", "googleNews", "webMultimodal"]),
    );
  });

  it("shows Keywords and Brand for web, after Devices", () => {
    expect(visibleTabs("web")).toEqual([
      "queries",
      "pages",
      "countries",
      "devices",
      "brand",
      "appearance",
      "indexing",
      "sitemaps",
      "indexnow",
    ]);
  });

  it.each(["googleNews", "webMultimodal"] as const)(
    "hides Keywords and Brand for %s",
    (type) => {
      expect(visibleTabs(type)).toEqual([
        "pages",
        "countries",
        "devices",
        "appearance",
        "indexing",
        "sitemaps",
        "indexnow",
      ]);
    },
  );

  it("hides Keywords, Brand and Devices for Discover (no device data)", () => {
    expect(searchTypeHasDevices("discover")).toBe(false);
    expect(searchTypeHasDevices("googleNews")).toBe(true);
    expect(visibleTabs("discover")).toEqual([
      "pages",
      "countries",
      "appearance",
      "indexing",
      "sitemaps",
      "indexnow",
    ]);
    expect(resolveTab("devices", "discover")).toBe("pages");
  });

  it("defaults to Keywords, or Pages when there are no keywords", () => {
    expect(resolveTab(undefined, "web")).toBe("queries");
    expect(resolveTab(undefined, "discover")).toBe("pages");
  });

  it("moves a hidden tab in the URL to Pages and keeps a valid one", () => {
    expect(resolveTab("queries", "discover")).toBe("pages");
    expect(resolveTab("brand", "googleNews")).toBe("pages");
    expect(resolveTab("appearance", "discover")).toBe("appearance");
    expect(resolveTab("brand", "web")).toBe("brand");
  });
});
