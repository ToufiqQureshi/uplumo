import { describe, expect, it } from "vitest";
import { formatRange, monthCells, pickDay } from "./DateRangePicker";

describe("date range picker", () => {
  it("lays a month out in Monday-first weeks", () => {
    // 1 Nov 2026 is a Sunday: six blanks before it.
    const november = monthCells(2026, 10);
    expect(november.slice(0, 7)).toEqual([
      null,
      null,
      null,
      null,
      null,
      null,
      "2026-11-01",
    ]);
    expect(november.at(-1)).toBe("2026-11-30");
    expect(monthCells(2028, 1).at(-1)).toBe("2028-02-29");
  });

  it("starts a range, then ends it in either order", () => {
    const started = pickDay(
      { start: "2026-11-01", end: "2026-11-22" },
      "2026-11-10",
    );
    expect(started).toEqual({ start: "2026-11-10" });
    expect(pickDay(started, "2026-11-20")).toEqual({
      start: "2026-11-10",
      end: "2026-11-20",
    });
    expect(pickDay(started, "2026-11-02")).toEqual({
      start: "2026-11-02",
      end: "2026-11-10",
    });
    expect(pickDay(started, "2026-11-10")).toEqual({
      start: "2026-11-10",
      end: "2026-11-10",
    });
  });

  it("shows the year once unless the range crosses one", () => {
    expect(formatRange("2026-10-26", "2026-11-22")).not.toMatch(/2026.*2026/);
    expect(formatRange("2025-12-20", "2026-01-05")).toMatch(/2025.*2026/);
  });
});
