import { describe, expect, it } from "vitest";
import { outlineOf } from "./outline";

describe("outlineOf", () => {
  it.each([
    ["empty", "", []],
    ["no headings", "Just text.", []],
    [
      "levels one to three in order",
      "# A\ntext\n## B\n### C\n#### D\n## E",
      [
        { level: 1, text: "A" },
        { level: 2, text: "B" },
        { level: 3, text: "C" },
        { level: 2, text: "E" },
      ],
    ],
    ["needs a space after the hashes", "#NoSpace\n##Also no", []],
    [
      "ignores hash lines inside a code fence",
      "## Real\n```sh\n# a comment\n```\n## After",
      [
        { level: 2, text: "Real" },
        { level: 2, text: "After" },
      ],
    ],
    [
      "unicode headings",
      "## तकनीकी एसईओ क्या है?",
      [{ level: 2, text: "तकनीकी एसईओ क्या है?" }],
    ],
  ])("%s", (_name, content, expected) => {
    expect(outlineOf(content)).toEqual(expected);
  });
});
