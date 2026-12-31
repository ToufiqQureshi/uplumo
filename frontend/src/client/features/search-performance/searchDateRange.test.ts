import { describe, expect, it } from "vitest";
import {
  compareDatesFromSearch,
  monthPresetDates,
  searchCompareOptions,
  searchFromValue,
  searchPresets,
  validateSearchRange,
  valueFromSearch,
} from "@/client/features/search-performance/searchDateRange";
import {
  buildFilterInput,
  withoutComparison,
} from "@/client/features/search-performance/searchPerformanceQueries";
import { shiftMonths } from "@/client/lib/dateWindows";
import {
  searchPerformanceSearchSchema,
  type SearchPerformanceSearch,
} from "@/types/schemas/search-performance";

const day = (year: number, month: number, date: number) =>
  new Date(Date.UTC(year, month - 1, date));

/** Search Console data lags three days behind today. */
const latestFor = (today: Date) =>
  new Date(today.getTime() - 3 * 24 * 60 * 60 * 1000);

describe("monthPresetDates", () => {
  it.each([
    // today, expected "Last month"
    [day(2026, 11, 20), "2026-10-01", "2026-10-31"], // 31-day month
    [day(2026, 3, 15), "2026-02-01", "2026-02-28"], // February
    [day(2024, 3, 15), "2024-02-01", "2024-02-29"], // leap February
    [day(2027, 1, 10), "2026-12-01", "2026-12-31"], // across a year
  ])("gives the whole previous month on %s", (today, startDate, endDate) => {
    expect(monthPresetDates("last_month", today, latestFor(today))).toEqual({
      startDate,
      endDate,
    });
  });

  it("ends last month at the newest data day when Google is still behind", () => {
    const today = day(2026, 11, 2);
    expect(monthPresetDates("last_month", today, latestFor(today))).toEqual({
      startDate: "2026-10-01",
      endDate: "2026-10-30",
    });
  });

  it("runs this month from the 1st to the newest data day", () => {
    const today = day(2026, 11, 20);
    expect(monthPresetDates("this_month", today, latestFor(today))).toEqual({
      startDate: "2026-11-01",
      endDate: "2026-11-17",
    });
  });

  it("offers no 'this month' before the month has a data day", () => {
    const today = day(2026, 11, 2);
    expect(monthPresetDates("this_month", today, latestFor(today))).toBeNull();
  });
});

describe("shiftMonths", () => {
  it.each([
    ["2026-03-31", 1, "2026-02-28"],
    ["2024-03-31", 1, "2024-02-29"],
    ["2026-02-15", 3, "2025-11-15"],
    ["2026-05-28", 16, "2025-01-28"],
  ])("moves %s back %i months to %s", (from, months, expected) => {
    expect(shiftMonths(from, -months)).toBe(expected);
  });
});

// Search Console's newest day is 28 Nov; it keeps data back to 1 Aug 2025.
const now = new Date("2026-12-01T10:00:00Z");

const search = (value: SearchPerformanceSearch = {}): SearchPerformanceSearch =>
  value;

describe("the comparison in the URL", () => {
  it("only offers custom comparison dates that Google still has", () => {
    const fullHistory = valueFromSearch(
      { range: "last_16_months" },
      now,
    ).period;
    const custom = (period: typeof fullHistory) =>
      searchCompareOptions(period, now).find((option) => option.custom);
    expect(custom(fullHistory)?.disabledReason).toContain("more recent");
    expect(
      custom({ ...fullHistory, key: "custom", startDate: "2025-08-05" }),
    ).toMatchObject({
      dates: { startDate: "2025-08-01", endDate: "2025-08-04" },
    });
  });
  it("ignores values it does not know", () => {
    const parsed = searchPerformanceSearchSchema.parse({
      compare: "weekly",
      compareStart: "yesterday",
      compareEnd: "2026-13-45x",
      gaCompareStart: "last week",
    });
    expect(parsed.compare).toBeUndefined();
    expect(parsed.compareStart).toBeUndefined();
    expect(parsed.compareEnd).toBeUndefined();
    expect(parsed.gaCompareStart).toBeUndefined();
    expect(
      searchPerformanceSearchSchema.parse({
        compare: "custom",
        compareStart: "2026-10-01",
        compareEnd: "2026-10-31",
      }),
    ).toMatchObject({
      compare: "custom",
      compareStart: "2026-10-01",
      compareEnd: "2026-10-31",
    });
  });

  it("sends no comparison dates for the previous period", () => {
    expect(buildFilterInput(search(), now)).toEqual({
      dateRange: "last_28_days",
      searchType: "web",
    });
    expect(
      buildFilterInput(search({ compare: "previous" }), now),
    ).not.toHaveProperty("compareStartDate");
    // A custom comparison missing a date is the previous period.
    expect(
      buildFilterInput(
        search({ compare: "custom", compareStart: "2026-10-01" }),
        now,
      ),
    ).not.toHaveProperty("compareStartDate");
  });

  it("sends the same dates a year earlier for year over year", () => {
    // Last 28 days on 1 Dec 2026: 1 Nov to 28 Nov (28 days, the server's window).
    expect(buildFilterInput(search({ compare: "year" }), now)).toMatchObject({
      dateRange: "last_28_days",
      compareStartDate: "2025-11-01",
      compareEndDate: "2025-11-28",
    });
    expect(
      buildFilterInput(
        search({
          compare: "year",
          startDate: "2026-02-01",
          endDate: "2026-02-28",
        }),
        now,
      ),
    ).toMatchObject({
      startDate: "2026-02-01",
      compareStartDate: "2025-02-01",
      compareEndDate: "2025-02-28",
    });
  });

  it("sends the chosen dates for a custom comparison", () => {
    expect(
      buildFilterInput(
        search({
          compare: "custom",
          compareStart: "2026-09-01",
          compareEnd: "2026-09-28",
        }),
        now,
      ),
    ).toMatchObject({
      compareStartDate: "2026-09-01",
      compareEndDate: "2026-09-28",
    });
  });

  it("changes the report's key with the comparison, and the tables' key does not", () => {
    const previous = buildFilterInput(search(), now);
    const year = buildFilterInput(search({ compare: "year" }), now);
    expect(JSON.stringify(year)).not.toBe(JSON.stringify(previous));
    expect(withoutComparison(year)).toEqual(previous);
  });

  it.each([
    ["last_7_days", "2026-11-22"],
    ["last_28_days", "2026-11-01"],
    ["last_3_months", "2026-08-29"],
    ["last_6_months", "2026-05-29"],
  ] as const)(
    "starts %s on %s and ends on the latest final day (28 Nov)",
    (range, startDate) => {
      expect(valueFromSearch(search({ range }), now).period).toEqual({
        key: range,
        startDate,
        endDate: "2026-11-28",
      });
    },
  );

  it("is what the dialog shows for a URL, and what Apply writes back", () => {
    const value = valueFromSearch(
      search({ compare: "year", range: "last_7_days" }),
      now,
    );
    expect(value.period).toEqual({
      key: "last_7_days",
      startDate: "2026-11-22",
      endDate: "2026-11-28",
    });
    expect(value.compare).toEqual({
      mode: "year",
      startDate: "2025-11-22",
      endDate: "2025-11-28",
    });
    expect(searchFromValue(value)).toMatchObject({
      range: "last_7_days",
      startDate: undefined,
      compare: "year",
      compareStart: undefined,
    });
    expect(
      searchFromValue({
        period: {
          key: "custom",
          startDate: "2026-11-01",
          endDate: "2026-11-20",
        },
        compare: {
          mode: "custom",
          startDate: "2026-10-01",
          endDate: "2026-10-20",
        },
      }),
    ).toEqual({
      page: undefined,
      range: undefined,
      startDate: "2026-11-01",
      endDate: "2026-11-20",
      compare: "custom",
      compareStart: "2026-10-01",
      compareEnd: "2026-10-20",
    });
    expect(compareDatesFromSearch(search(), now)).toBeNull();
  });

  it("matches a calendar month in the URL to its preset", () => {
    const value = valueFromSearch(
      search({ startDate: "2026-11-01", endDate: "2026-11-28" }),
      now,
    );
    expect(value.period.key).toBe("last_month");
    // 1 December has no day with final data yet, so there is no "This month".
    expect(searchPresets(now).map((preset) => preset.key)).not.toContain(
      "this_month",
    );
  });
});

const year = (list: ReturnType<typeof searchCompareOptions>) =>
  list.find((option) => option.mode === "year");

describe("what Search Console allows", () => {
  const period = {
    key: "custom",
    startDate: "2026-11-01",
    endDate: "2026-11-28",
  };
  const custom = (startDate: string, endDate: string) => ({
    period,
    compare: { mode: "custom", startDate, endDate },
  });

  it("accepts a comparison of the same length, or up to 3 days longer", () => {
    expect(
      validateSearchRange(custom("2026-10-04", "2026-10-31"), now),
    ).toEqual({ compare: null });
    // 31 days against 28.
    expect(
      validateSearchRange(custom("2026-10-01", "2026-10-31"), now),
    ).toEqual({ compare: null });
  });

  it("refuses a comparison more than 3 days longer than the period", () => {
    expect(
      validateSearchRange(custom("2026-09-30", "2026-10-31"), now).compare,
    ).toContain("at most 3 days longer");
  });

  it("refuses a comparison that starts before the 16 months it keeps", () => {
    expect(
      validateSearchRange(custom("2025-07-05", "2025-08-01"), now).compare,
    ).toContain("16 months");
    expect(
      validateSearchRange(custom("2025-08-01", "2025-08-28"), now).compare,
    ).toBeNull();
  });

  it("refuses a comparison that overlaps the period", () => {
    expect(
      validateSearchRange(custom("2026-10-20", "2026-11-01"), now).compare,
    ).toContain("end before the period starts");
  });

  it("refuses a period that ends after the data is ready or is too old", () => {
    const ends = (endDate: string) =>
      validateSearchRange(
        {
          period: { key: "custom", startDate: "2025-01-01", endDate },
          compare: { mode: "previous", startDate: "", endDate: "" },
        },
        now,
      ).period;
    expect(ends("2026-11-29")).toContain("2026-11-28");
    expect(ends("2025-07-31")).toContain("16 months");
    expect(ends("2026-11-28")).toBeUndefined();
  });

  it("switches year over year off when last year's dates are gone", () => {
    const options = (startDate: string, endDate: string) =>
      searchCompareOptions({ key: "custom", startDate, endDate }, now);
    expect(year(options("2026-10-01", "2026-10-31"))?.disabledReason).toBe(
      undefined,
    );
    expect(year(options("2026-10-01", "2026-10-31"))?.dates).toEqual({
      startDate: "2025-10-01",
      endDate: "2025-10-31",
    });
    expect(year(options("2026-09-01", "2026-09-30"))?.disabledReason).toBe(
      undefined,
    );
    expect(year(options("2026-07-01", "2026-07-31"))?.disabledReason).toContain(
      "16 months",
    );
  });

  it("warns when the previous period is older than Search Console keeps", () => {
    const previous = searchCompareOptions(
      { key: "last_16_months", startDate: "2025-08-01", endDate: "2026-11-28" },
      now,
    ).find((option) => option.mode === "previous");
    expect(previous?.note).toContain("goes back too far");
    expect(previous?.disabledReason).toBeUndefined();
  });
});

describe("dates that are not real days", () => {
  it("are dropped from the URL, so the page uses the default range", () => {
    const parsed = searchPerformanceSearchSchema.parse({
      startDate: "2026-13-01",
      endDate: "2026-02-30",
      compare: "custom",
      compareStart: "2026-00-10",
      compareEnd: "2026-11-31",
      gaStart: "2026-13-01",
      gaEnd: "2026-04-31",
      gaCompareStart: "2026-02-29",
      gaCompareEnd: "9999-99-99",
    });
    expect(parsed).toMatchObject({
      startDate: undefined,
      endDate: undefined,
      compareStart: undefined,
      compareEnd: undefined,
      gaStart: undefined,
      gaEnd: undefined,
      gaCompareStart: undefined,
      gaCompareEnd: undefined,
    });
    expect(() => buildFilterInput(parsed, now)).not.toThrow();
    expect(buildFilterInput(parsed, now)).toEqual({
      dateRange: "last_28_days",
      searchType: "web",
    });
    expect(() => valueFromSearch(parsed, now)).not.toThrow();
  });

  it("keeps a real leap day", () => {
    expect(
      searchPerformanceSearchSchema.parse({ startDate: "2028-02-29" })
        .startDate,
    ).toBe("2028-02-29");
  });
});
