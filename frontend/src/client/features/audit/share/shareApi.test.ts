import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/client/lib/uplumoApi";
import {
  createAuditShare,
  getPublicRoleReport,
  listAuditShares,
  revokeAuditShare,
} from "./shareApi";

const report = {
  role: "developer",
  audit: {
    id: "a1",
    startUrl: "https://example.com/",
    startedAt: "2026-12-01T10:00:00Z",
    completedAt: "2026-12-01T10:05:00Z",
    pagesCrawled: 12,
    status: "completed",
  },
  summary: { total: 3, critical: 1, warning: 2, info: 0 },
  issues: [
    {
      type: "missing-viewport",
      title: "Missing viewport tag",
      severity: "critical",
      explanation: "Mobile browsers zoom out.",
      howToFix: "Add the tag.",
      snippet: "<meta name=viewport>",
      evidence: [{ pageUrl: "https://example.com/x", details: { count: 2 } }],
      affectedUrls: ["https://example.com/x"],
      affectedUrlCount: 1,
    },
  ],
  passed: ["Valid HTML language"],
};

afterEach(() => {
  vi.restoreAllMocks();
});

describe("getPublicRoleReport", () => {
  it("reads the report from the public route with the token encoded", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(Response.json(report));
    const parsed = await getPublicRoleReport("a b/c");
    expect(fetchMock.mock.calls[0][0]).toBe(
      "/api/v1/public/audit-reports/a%20b%2Fc",
    );
    expect(fetchMock.mock.calls[0][1]?.method).toBe("GET");
    expect(parsed.issues[0].title).toBe("Missing viewport tag");
    expect(parsed.passed).toEqual(["Valid HTML language"]);
  });

  it("keeps the 404 status so the page can say the link expired", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      Response.json(
        { error: { code: "not_found", message: "expired" } },
        { status: 404 },
      ),
    );
    const error = await getPublicRoleReport("t").catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 404 });
  });

  it.each([
    ["an unknown role", { ...report, role: "boss" }],
    [
      "an unknown severity",
      { ...report, issues: [{ ...report.issues[0], severity: "fatal" }] },
    ],
    ["missing passed checks", { ...report, passed: undefined }],
  ])("rejects a response with %s", async (_name, body) => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(Response.json(body));
    await expect(getPublicRoleReport("t")).rejects.toThrow();
  });
});

describe("share management calls", () => {
  it("posts create, list and revoke to the project-scoped share routes", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        Response.json({
          id: "s1",
          url: "https://uplumo.com/r/audit/tok",
          role: "seo",
          expiresAt: "2026-12-08T10:00:00Z",
        }),
      )
      .mockResolvedValueOnce(
        Response.json({
          shares: [
            {
              id: "s1",
              role: "seo",
              createdAt: "2026-12-01T10:00:00Z",
              expiresAt: "2026-12-08T10:00:00Z",
            },
          ],
        }),
      )
      .mockResolvedValueOnce(Response.json({ success: true }));

    await createAuditShare({
      data: { projectId: "p 1", auditId: "a1", role: "seo", expiresInDays: 7 },
    });
    const list = await listAuditShares({
      data: { projectId: "p 1", auditId: "a1" },
    });
    await revokeAuditShare({
      data: { projectId: "p 1", auditId: "a1", shareId: "s1" },
    });

    expect(fetchMock.mock.calls.map((call) => call[0])).toEqual([
      "/api/v1/projects/p%201/audit/shares/create",
      "/api/v1/projects/p%201/audit/shares/list",
      "/api/v1/projects/p%201/audit/shares/revoke",
    ]);
    expect(fetchMock.mock.calls[0][1]?.body).toBe(
      JSON.stringify({ auditId: "a1", role: "seo", expiresInDays: 7 }),
    );
    expect(fetchMock.mock.calls[2][1]?.body).toBe(
      JSON.stringify({ auditId: "a1", shareId: "s1" }),
    );
    expect(list.shares).toHaveLength(1);
  });
});
