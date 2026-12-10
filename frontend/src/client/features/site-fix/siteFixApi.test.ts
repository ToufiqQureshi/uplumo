import { expect, it } from "vitest";
import {
  changedFields,
  charCount,
  installErrorText,
  issueText,
} from "./siteFixApi";

it("sends only fields that changed, with spaces tidied", () => {
  const page = { seoTitle: "Home", description: "Old" };
  expect(changedFields(page, "Home", "Old")).toBeNull();
  expect(changedFields(page, "  New   title ", "Old")).toEqual({
    title: "New title",
  });
  expect(changedFields(page, "", "New text")).toEqual({
    description: "New text",
  });
});

it("counts characters, not bytes", () => {
  expect(charCount(" चाय ")).toBe(3);
  expect(charCount("🙂🙂")).toBe(2);
});

it("names audit issues in plain English", () => {
  expect(issueText("title-too-long")).toBe("Title too long");
  expect(issueText("something-new")).toBe("something-new");
});

it("explains an install that came back with an error", () => {
  expect(installErrorText("install_failed")).toMatch(/verified/);
  expect(installErrorText("<script>")).toBe(
    "The install did not finish. Try again.",
  );
});
