import { describe, expect, it } from "vitest";
import { ApiError } from "@/client/lib/uplumoApi";
import { isRefreshRequired, truncateMiddle } from "./backlinksPageUtils";

describe("truncateMiddle", () => {
  it("never returns a string longer than maxLength", () => {
    const value = "/very/long/path/segment/that/keeps/going/here";
    for (let maxLength = 0; maxLength <= value.length; maxLength++) {
      expect(truncateMiddle(value, maxLength).length).toBeLessThanOrEqual(
        maxLength,
      );
    }
  });

  it("keeps head and tail around a middle ellipsis", () => {
    expect(truncateMiddle("abcdefghijklmno", 10)).toBe("abc...mno");
    expect(truncateMiddle("/very/long/path/segment/here", 12)).toBe(
      "/ver...here",
    );
  });
});

describe("isRefreshRequired", () => {
  it("is true only for the server's expired-cache answer", () => {
    expect(isRefreshRequired(new ApiError(409, "refresh_required", "x"))).toBe(
      true,
    );
    expect(isRefreshRequired(new ApiError(409, "already_running", "x"))).toBe(
      false,
    );
    expect(isRefreshRequired(new ApiError(500, "internal", "x"))).toBe(false);
    expect(isRefreshRequired(new Error("refresh_required"))).toBe(false);
    expect(isRefreshRequired(null)).toBe(false);
  });
});
