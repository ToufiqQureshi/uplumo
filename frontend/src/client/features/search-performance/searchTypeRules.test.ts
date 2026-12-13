import { describe, expect, it } from "vitest";
import {
  emptyReportReason,
  hasNoDataForSearchType,
  noDataForSearchTypeMessage,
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

  it("shows Keywords, Opportunities and Brand for web", () => {
    expect(visibleTabs("web")).toEqual([
      "queries",
      "pages",
      "opportunities",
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
    "hides Keywords, Opportunities and Brand for %s",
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

describe("search types with no data", () => {
  it.each(GSC_SEARCH_TYPES.filter((type) => type !== "web"))(
    "%s with zero impressions is an empty type, not a broken page",
    (type) => {
      expect(hasNoDataForSearchType(type, 0, 0, false)).toBe(true);
      expect(hasNoDataForSearchType(type, 1, 0, false)).toBe(false);
    },
  );

  it("never hides Web, which says 'no data yet' on its own", () => {
    expect(hasNoDataForSearchType("web", 0, 0, false)).toBe(false);
  });

  it("keeps the normal screen when traffic dropped to zero, so the drop shows", () => {
    expect(hasNoDataForSearchType("discover", 0, 40, false)).toBe(false);
  });

  it("keeps the normal screen when a filter may be why the data is empty", () => {
    expect(hasNoDataForSearchType("discover", 0, 0, true)).toBe(false);
  });

  it("names the type with the same label as the type filter", () => {
    expect(noDataForSearchTypeMessage("discover")).toBe(
      "Google has no Discover data for this site in this period.",
    );
    expect(noDataForSearchTypeMessage("webMultimodal")).toBe(
      "Google has no Google Lens data for this site in this period.",
    );
  });
});

describe("why a report is empty", () => {
  it("blames the brand filter first, then the search type, never other filters", () => {
    expect(emptyReportReason("web", 0, 0, { brand: "BRANDED" })).toBe("brand");
    expect(
      emptyReportReason("image", 0, 0, {
        brand: "NON_BRANDED",
        country: "ind",
      }),
    ).toBe("brand");
    expect(emptyReportReason("discover", 0, 0, {})).toBe("type");
    expect(emptyReportReason("discover", 0, 0, { country: "ind" })).toBeNull();
    expect(emptyReportReason("web", 0, 0, {})).toBeNull();
    expect(emptyReportReason("web", 0, 3, { brand: "BRANDED" })).toBeNull();
  });
});
