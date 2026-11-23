import { describe, expect, it } from "vitest";
import { newWidget, type Widget } from "./reportLayout";
import { thumbnailRows } from "./pageThumbnail";

describe("pageThumbnail", () => {
  it("returns empty array for empty widget list", () => {
    expect(thumbnailRows([])).toEqual([]);
  });

  it("renders a full widget as 'full'", () => {
    const widgets: Widget[] = [newWidget("heading")];
    expect(thumbnailRows(widgets)).toEqual(["full"]);
  });

  it("renders two consecutive half-width widgets as one 'half-pair'", () => {
    const widgets: Widget[] = [
      { ...newWidget("gsc_queries"), width: "half" },
      { ...newWidget("gsc_pages"), width: "half" },
    ];
    expect(thumbnailRows(widgets)).toEqual(["half-pair"]);
  });

  it("renders [full, half, half, full] as ['full', 'half-pair', 'full']", () => {
    const widgets: Widget[] = [
      newWidget("summary"), // full
      { ...newWidget("gsc_queries"), width: "half" }, // half
      { ...newWidget("gsc_pages"), width: "half" }, // half
      newWidget("gsc_trend"), // full
    ];
    expect(thumbnailRows(widgets)).toEqual(["full", "half-pair", "full"]);
  });

  it("renders [half, full] as ['half', 'full']", () => {
    const widgets: Widget[] = [
      { ...newWidget("gsc_queries"), width: "half" },
      newWidget("summary"),
    ];
    expect(thumbnailRows(widgets)).toEqual(["half", "full"]);
  });

  it("renders [half, half, half] as ['half-pair', 'half']", () => {
    const widgets: Widget[] = [
      { ...newWidget("gsc_queries"), width: "half" },
      { ...newWidget("gsc_pages"), width: "half" },
      { ...newWidget("ga4_channels"), width: "half" },
    ];
    expect(thumbnailRows(widgets)).toEqual(["half-pair", "half"]);
  });

  it("truncates to at most 6 rows", () => {
    const widgets: Widget[] = Array.from({ length: 10 }, () =>
      newWidget("summary"),
    );
    const result = thumbnailRows(widgets);
    expect(result).toHaveLength(6);
    expect(result).toEqual(["full", "full", "full", "full", "full", "full"]);
  });

  it("never pairs a half widget with a heading after it", () => {
    const widgets: Widget[] = [
      { ...newWidget("gsc_queries"), width: "half" },
      { ...newWidget("heading"), width: "half" },
    ];
    expect(thumbnailRows(widgets)).toEqual(["half", "full"]);
  });

  it("treats heading widgets as full-width even if they have width set", () => {
    const widgets: Widget[] = [
      { ...newWidget("heading"), width: "half" },
      { ...newWidget("gsc_queries"), width: "half" },
    ];
    expect(thumbnailRows(widgets)).toEqual(["full", "half"]);
  });
});
