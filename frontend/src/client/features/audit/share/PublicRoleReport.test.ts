import { describe, expect, it } from "vitest";
import { ApiError } from "@/client/lib/uplumoApi";
import { evidenceLine, unavailableMessage } from "./PublicRoleReport";

describe("unavailableMessage", () => {
  it.each([
    [new ApiError(404, "not_found", "x"), /expired or was revoked/],
    [new ApiError(429, "rate_limited", "x"), /Too many requests/],
    [new ApiError(0, "invalid_response", "x"), /could not load/],
    [new Error("boom"), /could not load/],
  ])("explains %s", (error, expected) => {
    expect(unavailableMessage(error)).toMatch(expected);
  });
});

describe("evidenceLine", () => {
  it("words details like the issues screen", () => {
    expect(
      evidenceLine({
        pageUrl: "https://example.com/blog",
        details: { lcpMs: 4111.209255963038, device: "mobile" },
      }),
    ).toBe("https://example.com/blog - Mobile · LCP 4.1 s");
  });

  it("joins lists with commas", () => {
    expect(
      evidenceLine({
        pageUrl: "https://example.com/robots.txt",
        details: { crawlers: ["ChatGPT-User", "Amazonbot"] },
      }),
    ).toBe("https://example.com/robots.txt - ChatGPT-User, Amazonbot");
  });
});
