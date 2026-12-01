import { describe, expect, it } from "vitest";
import {
  chooseReportPeriod,
  compareError,
  defaultReportTitle,
  monthBefore,
  reportInput,
  reportPeriodError,
  reportPeriodLabel,
  suggestedCompare,
  thisMonthAvailable,
} from "./SiteReportPeriod";

describe("reportPeriod", () => {
  // Same window as the Go service: it ends three days before today (UTC).
  it.each([
    [7, "28 Oct – 3 Nov 2026"],
    [28, "7 Oct – 3 Nov 2026"],
    [90, "6 Aug – 3 Nov 2026"],
  ] as const)("%i days", (days, label) => {
    expect(
      reportPeriodLabel({ key: days }, new Date("2026-11-06T23:30:00Z")),
    ).toBe(label);
  });

  it("shows both years when the window crosses New Year", () => {
    expect(
      reportPeriodLabel({ key: 28 }, new Date("2027-01-10T00:00:00Z")),
    ).toBe("11 Dec 2026 – 7 Jan 2027");
  });

  it("keeps the complete previous calendar month even before its data is ready", () => {
    const now = new Date("2027-01-01T18:00:00Z");
    const range = chooseReportPeriod("last-month", { key: 28 }, now);
    expect(range).toEqual({
      key: "last-month",
      startDate: "2026-12-01",
      endDate: "2026-12-31",
    });
    expect(reportPeriodError(range, now)).toContain("29 Dec 2026");
    expect(reportPeriodLabel(range)).toBe("1 Dec – 31 Dec 2026");
  });
});

describe("comparison", () => {
  const now = new Date("2026-11-28T10:00:00Z");

  it("offers this month from the 1st to the latest available day", () => {
    expect(chooseReportPeriod("this-month", { key: 28 }, now)).toEqual({
      key: "this-month",
      startDate: "2026-11-01",
      endDate: "2026-11-25",
    });
  });

  it("disables this month until it has a day with final data", () => {
    expect(thisMonthAvailable(new Date("2026-11-03T10:00:00Z"))).toBe(false);
    expect(thisMonthAvailable(new Date("2026-11-04T10:00:00Z"))).toBe(true);
    const early = new Date("2026-11-02T10:00:00Z");
    expect(
      reportPeriodError(
        chooseReportPeriod("this-month", { key: 28 }, early),
        early,
      ),
    ).toContain("no day with final data");
  });

  it("keeps the title in step with the period and comparison", () => {
    const date = new Date("2026-11-06T10:00:00Z");
    const october = chooseReportPeriod("last-month", { key: 28 }, date);
    expect(defaultReportTitle(october, { mode: "previous" }, date)).toBe(
      "SEO report · 1 Oct – 31 Oct 2026",
    );
    expect(defaultReportTitle(october, { mode: "month" }, date)).toBe(
      "SEO report · 1 Oct – 31 Oct 2026 · month on month",
    );
    expect(defaultReportTitle(october, { mode: "year" }, date)).toBe(
      "SEO report · 1 Oct – 31 Oct 2026 · year on year",
    );
  });

  it("suggests the month comparison for calendar months only", () => {
    const month = {
      key: "last-month",
      startDate: "2026-10-01",
      endDate: "2026-10-31",
    } as const;
    expect(suggestedCompare(month, { mode: "previous" }, now)).toEqual({
      mode: "month",
    });
    expect(suggestedCompare({ key: 28 }, { mode: "month" }, now)).toEqual({
      mode: "previous",
    });
    expect(suggestedCompare({ key: 28 }, { mode: "year" }, now)).toEqual({
      mode: "year",
    });
    expect(reportInput({ key: 28 }, { mode: "year" })).toEqual({
      periodDays: 28,
      compare: "year",
    });
  });
});

describe("custom comparison", () => {
  const now = new Date("2026-12-10T10:00:00Z");
  const november = {
    key: "custom",
    startDate: "2026-11-01",
    endDate: "2026-11-30",
  } as const;
  const october = {
    mode: "custom",
    startDate: "2026-10-01",
    endDate: "2026-10-31",
  } as const;

  it("starts as the calendar month before the period", () => {
    expect(monthBefore(november, now)).toEqual({
      startDate: "2026-10-01",
      endDate: "2026-10-31",
    });
    // A period that starts mid-month still compares with the whole month before.
    expect(
      monthBefore(
        { key: "custom", startDate: "2027-01-07", endDate: "2027-01-20" },
        now,
      ),
    ).toEqual({ startDate: "2026-12-01", endDate: "2026-12-31" });
    // A rolling preset uses its own start (28 days ending 7 Dec start on 10 Nov).
    expect(monthBefore({ key: 28 }, now)).toEqual({
      startDate: "2026-10-01",
      endDate: "2026-10-31",
    });
  });

  it("sends the chosen dates and names them in the title", () => {
    expect(reportInput(november, october)).toEqual({
      startDate: "2026-11-01",
      endDate: "2026-11-30",
      compare: "custom",
      compareStartDate: "2026-10-01",
      compareEndDate: "2026-10-31",
    });
    expect(reportInput(november, { mode: "year" })).not.toHaveProperty(
      "compareStartDate",
    );
    expect(defaultReportTitle(november, october, now)).toBe(
      "SEO report · 1 Nov – 30 Nov 2026 · vs 1 Oct – 31 Oct 2026",
    );
  });

  it.each([
    [
      { ...october, endDate: "2026-11-01" },
      "must end before the report period starts",
    ],
    [
      { ...october, endDate: "2026-11-15" },
      "must end before the report period starts",
    ],
    [
      { ...october, startDate: "2026-11-02", endDate: "2026-10-01" },
      "valid comparison",
    ],
    [{ ...october, startDate: "" }, "valid comparison"],
    [{ ...october, startDate: "2026-06-01" }, "up to 90 days"],
  ] as const)("rejects %j", (compare, message) => {
    expect(compareError(november, compare, now)).toContain(message);
  });

  it("accepts dates of a different length that end before the period", () => {
    expect(compareError(november, october, now)).toBeNull();
    expect(
      compareError(
        november,
        { ...october, endDate: "2026-10-31", startDate: "2026-08-03" },
        now,
      ),
    ).toBeNull(); // exactly 90 days
    expect(compareError(november, { mode: "year" }, now)).toBeNull();
  });

  it("keeps custom dates when a preset still clears them, else falls back", () => {
    expect(suggestedCompare({ key: 7 }, october, now)).toEqual(october);
    expect(suggestedCompare(november, october, now)).toEqual(october);
    // A period that now overlaps the comparison drops it.
    const overlapping = {
      key: "custom",
      startDate: "2026-10-20",
      endDate: "2026-11-05",
    } as const;
    expect(suggestedCompare(overlapping, october, now)).toEqual({
      mode: "previous",
    });
    const lastMonth = {
      key: "last-month",
      startDate: "2026-10-01",
      endDate: "2026-10-31",
    } as const;
    expect(suggestedCompare(lastMonth, october, now)).toEqual({
      mode: "month",
    });
  });
});
