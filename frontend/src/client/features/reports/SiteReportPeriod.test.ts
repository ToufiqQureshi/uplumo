import { describe, expect, it } from "vitest";
import {
  chooseReportPeriod,
  defaultReportTitle,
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
    expect(defaultReportTitle(october, "previous", date)).toBe(
      "SEO report · 1 Oct – 31 Oct 2026",
    );
    expect(defaultReportTitle(october, "month", date)).toBe(
      "SEO report · 1 Oct – 31 Oct 2026 · month on month",
    );
    expect(defaultReportTitle(october, "year", date)).toBe(
      "SEO report · 1 Oct – 31 Oct 2026 · year on year",
    );
  });

  it("suggests the month comparison for calendar months only", () => {
    expect(suggestedCompare("last-month", "previous")).toBe("month");
    expect(suggestedCompare(28, "month")).toBe("previous");
    expect(suggestedCompare(28, "year")).toBe("year");
    expect(reportInput({ key: 28 }, "year")).toEqual({
      periodDays: 28,
      compare: "year",
    });
  });
});
