import { expect, it } from "vitest";
import {
  formatScheduleDate,
  formatScheduleMonth,
  parseRecipients,
} from "./reportScheduleApi";

it("reads addresses split by commas, semicolons and spaces", () => {
  expect(parseRecipients("  A@X.com,b@y.org ;c@z.io\nA@x.com ")).toEqual({
    emails: ["a@x.com", "b@y.org", "c@z.io"],
    error: null,
  });
  expect(parseRecipients("")).toEqual({ emails: [], error: null });
});

it("names the first bad address and the limit of five", () => {
  expect(parseRecipients("ok@x.com, nope").error).toContain("“nope”");
  expect(parseRecipients("Bob <bob@x.com>").error).not.toBeNull();
  expect(parseRecipients("a@x.com b@x.com c@x.com d@x.com e@x.com").error).toBe(
    null,
  );
  expect(
    parseRecipients("a@x.com b@x.com c@x.com d@x.com e@x.com f@x.com").error,
  ).toBe("Add up to 5 email addresses.");
  // A repeat is not a sixth person.
  expect(
    parseRecipients("a@x.com b@x.com c@x.com d@x.com e@x.com E@x.com").error,
  ).toBeNull();
});

it("accepts non-ASCII addresses", () => {
  expect(parseRecipients("Jürgen@Müller.example").emails).toEqual([
    "jürgen@müller.example",
  ]);
});

it("writes dates and months in plain English", () => {
  expect(formatScheduleDate("2027-01-04")).toBe("4 Jan 2027");
  expect(formatScheduleMonth("2026-11")).toBe("November 2026");
});
