import { describe, expect, it } from "vitest";
import { ApiError } from "@/client/lib/uplumoApi";
import { unavailableMessage } from "./PublicRoleReport";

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
