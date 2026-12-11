import { afterEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";
import { QueryClient } from "@tanstack/react-query";
import { searchPerformanceSearchSchema } from "@/types/schemas/search-performance";
import { getSearchPerformanceReport } from "./searchPerformanceApi";
import {
  buildFilterInput,
  tableQueryOptions,
  topQueryForPage,
} from "./searchPerformanceQueries";

afterEach(() => vi.restoreAllMocks());

describe("search performance table query", () => {
  it("uses the same project, pagination, and filters in its key and request", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(Response.json({ connected: false }));
    const options = tableQueryOptions("project/1", "query", 2, 50, {
      dateRange: "last_3_months",
      device: "MOBILE",
      country: "usa",
      queryFilter: { operator: "contains", expression: "dentist" },
    });
    expect(options.queryKey).toEqual([
      "searchPerformanceTable",
      "project/1",
      "query",
      2,
      50,
      {
        dateRange: "last_3_months",
        device: "MOBILE",
        country: "usa",
        queryFilter: { operator: "contains", expression: "dentist" },
      },
    ]);
    await new QueryClient().fetchQuery(options);
    const [path, init] = fetchMock.mock.calls[0];
    expect(path).toBe(
      "/api/v1/projects/project%2F1/gsc/search-performance/table",
    );
    expect(init?.method).toBe("POST");
    expect(init?.body).toBe(
      JSON.stringify({
        queryFilter: { operator: "contains", expression: "dentist" },
        dateRange: "last_3_months",
        searchType: "web",
        device: "MOBILE",
        country: "usa",
        dimension: "query",
        page: 2,
        pageSize: 50,
      }),
    );
  });
});

describe("search performance report request", () => {
  const now = new Date("2026-12-01T10:00:00Z");
  const sent = (init: RequestInit | undefined) => {
    const body = init?.body;
    if (typeof body !== "string") throw new Error("no JSON body was sent");
    return z.record(z.string(), z.unknown()).parse(JSON.parse(body));
  };
  const sentBody = async (search: Parameters<typeof buildFilterInput>[0]) => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(Response.json({ connected: false }));
    await getSearchPerformanceReport({
      data: { projectId: "p1", ...buildFilterInput(search, now) },
    });
    return sent(fetchMock.mock.calls[0][1]);
  };

  it("sends the earlier window for year over year and a custom comparison", async () => {
    expect(await sentBody({ compare: "year" })).toMatchObject({
      compareStartDate: "2025-11-01",
      compareEndDate: "2025-11-28",
    });
    vi.restoreAllMocks();
    expect(
      await sentBody({
        compare: "custom",
        compareStart: "2026-09-01",
        compareEnd: "2026-09-28",
      }),
    ).toMatchObject({
      compareStartDate: "2026-09-01",
      compareEndDate: "2026-09-28",
    });
  });

  it("sends none for the previous period, so the server keeps its own window", async () => {
    const body = await sentBody({});
    expect(body).not.toHaveProperty("compareStartDate");
    expect(body).not.toHaveProperty("compareEndDate");
  });
});

const tableRow = (key: string) => ({
  key,
  clicks: 3,
  impressions: 30,
  ctr: 0.1,
  position: 4,
});

const tableAnswer = (rows: unknown[]) =>
  Response.json({
    connected: true,
    dimension: "query",
    page: 1,
    pageSize: 25,
    hasNextPage: false,
    totalCount: rows.length,
    rows,
  });

function bodyOf(init: RequestInit | undefined) {
  const body = init?.body;
  if (typeof body !== "string") throw new Error("no JSON body was sent");
  return z.record(z.string(), z.unknown()).parse(JSON.parse(body));
}

describe("top search of one page", () => {
  it("asks for that page's searches in the table's own period, one read, no comparison", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(
        tableAnswer([tableRow("red shoes"), tableRow("shoes")]),
      );
    const found = await topQueryForPage("p1", "https://example.com/red", {
      dateRange: "last_3_months",
      compareStartDate: "2026-01-01",
      compareEndDate: "2026-01-28",
      country: "usa",
    });
    expect(found).toBe("red shoes");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [path, init] = fetchMock.mock.calls[0];
    expect(path).toBe("/api/v1/projects/p1/gsc/search-performance/table");
    const body = bodyOf(init);
    expect(body).toMatchObject({
      dimension: "query",
      dateRange: "last_3_months",
      country: "usa",
      pageFilter: { operator: "equals", expression: "https://example.com/red" },
    });
    expect(body).not.toHaveProperty("compareStartDate");
  });

  it("gives nothing when the page has no searches or Search Console is not connected", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(tableAnswer([]));
    expect(
      await topQueryForPage("p1", "https://example.com/x", {}),
    ).toBeUndefined();
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      Response.json({ connected: false }),
    );
    expect(
      await topQueryForPage("p1", "https://example.com/x", {}),
    ).toBeUndefined();
  });
});

describe("report from an older server", () => {
  const report = {
    connected: true,
    range: {
      startDate: "2026-09-26",
      endDate: "2026-10-24",
      prevStartDate: "2026-08-28",
      prevEndDate: "2026-09-25",
      comparisonAvailable: true,
    },
    totals: { clicks: 1, impressions: 10, ctr: 0.1, position: 4 },
    prevTotals: { clicks: 1, impressions: 10, ctr: 0.1, position: 4 },
    daily: [],
    strikingDistance: [],
    countries: [],
  };

  it("renders without the striking range, and keeps it when the server sends it", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(Response.json(report));
    const old = await getSearchPerformanceReport({ data: { projectId: "p1" } });
    expect(old.connected && old.strikingRange).toBeUndefined();
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      Response.json({ ...report, strikingRange: { min: 8, max: 20 } }),
    );
    const current = await getSearchPerformanceReport({
      data: { projectId: "p1" },
    });
    expect(current.connected && current.strikingRange).toEqual({
      min: 8,
      max: 20,
    });
  });
});

describe("brand filter", () => {
  const now = new Date("2026-12-01T10:00:00Z");

  it("sends Google's brand filter only where Google accepts it", () => {
    expect(buildFilterInput({ brand: "NON_BRANDED" }, now)).toMatchObject({
      brand: "NON_BRANDED",
    });
    // Google refuses brand together with a keyword filter.
    expect(
      buildFilterInput({ brand: "BRANDED", queryText: "shoes" }, now),
    ).not.toHaveProperty("brand");
    // Discover and Google News have no searches to split.
    expect(
      buildFilterInput({ brand: "BRANDED", searchType: "discover" }, now),
    ).not.toHaveProperty("brand");
    expect(buildFilterInput({}, now)).not.toHaveProperty("brand");
  });

  it("drops a brand value the URL made up", () => {
    expect(
      searchPerformanceSearchSchema.parse({ brand: "maybe" }).brand,
    ).toBeUndefined();
    expect(
      searchPerformanceSearchSchema.parse({ brand: "BRANDED" }).brand,
    ).toBe("BRANDED");
  });
});
