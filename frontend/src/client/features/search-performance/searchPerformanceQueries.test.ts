import { afterEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";
import { QueryClient } from "@tanstack/react-query";
import { getSearchPerformanceReport } from "./searchPerformanceApi";
import {
  buildFilterInput,
  tableQueryOptions,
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
      compareStartDate: "2025-10-31",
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
