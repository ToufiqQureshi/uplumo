import { afterEach, describe, expect, it, vi } from "vitest";
import { QueryClient } from "@tanstack/react-query";
import { z } from "zod";
import { ga4DatesFrom, ga4ValidateRange, ga4ValueFrom } from "./Ga4DateRange";
import { ga4OverviewQueryOptions } from "./ga4Api";

afterEach(() => vi.restoreAllMocks());

// Analytics has data up to yesterday: 30 Nov.
const now = new Date("2026-12-01T10:00:00Z");
const applied = { startDate: "2026-11-03", endDate: "2026-11-30" };

describe("the Analytics dialog value", () => {
  it("shows the last 28 days against the 28 before when the URL has no dates", () => {
    expect(ga4ValueFrom({}, applied, now)).toEqual({
      period: { key: "last_28_days", ...applied },
      compare: {
        mode: "previous",
        startDate: "2026-10-06",
        endDate: "2026-11-02",
      },
    });
  });

  it("tells a year-over-year window from a custom one by its dates", () => {
    const period = { startDate: "2026-11-01", endDate: "2026-11-30" };
    const year = ga4ValueFrom(
      {
        ...period,
        compareStartDate: "2025-11-01",
        compareEndDate: "2025-11-30",
      },
      applied,
      now,
    );
    expect(year.compare.mode).toBe("year");
    expect(year.period.key).toBe("last_month");
    const custom = ga4ValueFrom(
      {
        ...period,
        compareStartDate: "2026-09-01",
        compareEndDate: "2026-09-30",
      },
      applied,
      now,
    );
    expect(custom.compare.mode).toBe("custom");
  });

  it("writes no dates for the default and exact days for everything else", () => {
    expect(ga4DatesFrom(ga4ValueFrom({}, applied, now))).toEqual({});
    const year = {
      period: { key: "last_28_days", ...applied },
      compare: { mode: "year", startDate: "2025-11-03", endDate: "2025-11-30" },
    };
    expect(ga4DatesFrom(year)).toEqual({
      ...applied,
      compareStartDate: "2025-11-03",
      compareEndDate: "2025-11-30",
    });
    // Another period against the previous one: its days, no comparison dates.
    expect(
      ga4DatesFrom({
        period: {
          key: "last_7_days",
          startDate: "2026-11-24",
          endDate: "2026-11-30",
        },
        compare: {
          mode: "previous",
          startDate: "2026-11-17",
          endDate: "2026-11-23",
        },
      }),
    ).toEqual({ startDate: "2026-11-24", endDate: "2026-11-30" });
  });
});

describe("the Analytics overview request", () => {
  const sent = (init: RequestInit | undefined) => {
    const body = init?.body;
    if (typeof body !== "string") throw new Error("no JSON body was sent");
    return z.record(z.string(), z.unknown()).parse(JSON.parse(body));
  };
  const body = async (dates: Parameters<typeof ga4OverviewQueryOptions>[1]) => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(Response.json({}));
    await new QueryClient()
      .fetchQuery(ga4OverviewQueryOptions("p1", dates))
      .catch(() => undefined);
    return sent(fetchMock.mock.calls[0][1]);
  };

  it("sends the comparison dates, and none for the previous period", async () => {
    expect(
      await body({
        startDate: "2026-11-01",
        endDate: "2026-11-30",
        compareStartDate: "2025-11-01",
        compareEndDate: "2025-11-30",
      }),
    ).toEqual({
      startDate: "2026-11-01",
      endDate: "2026-11-30",
      compareStartDate: "2025-11-01",
      compareEndDate: "2025-11-30",
    });
    vi.restoreAllMocks();
    expect(
      await body({ startDate: "2026-11-01", endDate: "2026-11-30" }),
    ).toEqual({ startDate: "2026-11-01", endDate: "2026-11-30" });
  });

  it("keys the read by the comparison, so another comparison is another read", () => {
    const a = ga4OverviewQueryOptions("p1", {
      startDate: "2026-11-01",
      endDate: "2026-11-30",
    });
    const b = ga4OverviewQueryOptions("p1", {
      startDate: "2026-11-01",
      endDate: "2026-11-30",
      compareStartDate: "2025-11-01",
      compareEndDate: "2025-11-30",
    });
    expect(a.queryKey).not.toEqual(b.queryKey);
  });
});

describe("the newest day Analytics offers", () => {
  // 23:00 UTC on 1 Dec is already 2 Dec in Asia/Kolkata, so the property's
  // yesterday is 1 Dec while UTC's is 30 Nov.
  const late = new Date("2026-12-01T23:00:00Z");
  const kolkata = { startDate: "2026-11-04", endDate: "2026-12-01" };
  const errors = (
    dates: Parameters<typeof ga4ValueFrom>[0],
    window = kolkata,
  ) => ga4ValidateRange(ga4ValueFrom(dates, window, late), window, late);

  it("accepts the default period the server resolved ahead of UTC", () => {
    expect(errors({})).toEqual({ period: null, compare: null });
  });

  it("still refuses a day after the server's yesterday", () => {
    const value = ga4ValueFrom({}, kolkata, late);
    value.period.endDate = "2026-12-02";
    expect(ga4ValidateRange(value, kolkata, late).period).toContain(
      "2026-12-01",
    );
  });

  it("keeps UTC yesterday as the limit when the server's day is earlier", () => {
    const behind = { startDate: "2026-11-02", endDate: "2026-11-29" };
    const value = ga4ValueFrom({}, behind, late);
    value.period.endDate = "2026-11-30";
    expect(ga4ValidateRange(value, behind, late).period).toBeNull();
  });
});
