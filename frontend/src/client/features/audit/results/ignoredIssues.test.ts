import { expect, it } from "vitest";
import { partitionIgnoredIssues } from "./ignoredIssues";

const issue = (issueType: string, pageUrl: string) => ({ issueType, pageUrl });

it("moves only the exact (issue type, page) pair out of the count", () => {
  const issues = [
    issue("missing-title", "https://a.test/1"),
    issue("missing-title", "https://a.test/2"),
    issue("missing-h1", "https://a.test/1"),
  ];
  const result = partitionIgnoredIssues(issues, [
    issue("missing-title", "https://a.test/1"),
  ]);
  expect(result.ignored).toEqual([issue("missing-title", "https://a.test/1")]);
  expect(result.active).toEqual([
    issue("missing-title", "https://a.test/2"),
    issue("missing-h1", "https://a.test/1"),
  ]);
});

it("keeps everything when nothing is ignored or the list is empty", () => {
  expect(partitionIgnoredIssues([], [issue("x", "y")])).toEqual({
    active: [],
    ignored: [],
  });
  const one = [issue("x", "https://a.test/")];
  expect(partitionIgnoredIssues(one, []).active).toEqual(one);
});

it("does not confuse pairs whose joined text would collide", () => {
  const issues = [issue("a", "b|c"), issue("a|b", "c")];
  const result = partitionIgnoredIssues(issues, [issue("a", "b|c")]);
  expect(result.ignored).toEqual([issue("a", "b|c")]);
  expect(result.active).toEqual([issue("a|b", "c")]);
});

it("handles unicode URLs", () => {
  const url = "https://a.test/café/日本";
  expect(
    partitionIgnoredIssues([issue("t", url)], [issue("t", url)]).active,
  ).toEqual([]);
});
