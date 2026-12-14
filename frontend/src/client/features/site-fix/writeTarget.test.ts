import { expect, it } from "vitest";
import { siteFixTarget } from "./writeTarget";

it("recognizes www and does not assume a platform hostname is the project", () => {
  expect(
    siteFixTarget("example.com", "https://www.example.com/", "", "1").matches,
  ).toBe(true);
  expect(
    siteFixTarget("example.com", "https://demo.wixsite.com/store", "", "1"),
  ).toEqual({
    label: "https://demo.wixsite.com/store",
    matches: false,
  });
  expect(siteFixTarget(undefined, "", "", "unknown")).toEqual({
    label: "unknown",
    matches: false,
  });
  expect(
    siteFixTarget("example.com", "https://example.com.other.net", "", "1")
      .matches,
  ).toBe(false);
});
