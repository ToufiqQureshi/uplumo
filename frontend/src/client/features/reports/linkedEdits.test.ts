import { describe, expect, it } from "vitest";
import { linkedEdits } from "./linkedEdits";

type Field = Parameters<typeof linkedEdits>[0][number];

const field = (id: string, value: string, kind: Field["kind"] = "text") =>
  ({ id, label: `Label ${id}`, kind, value }) as Field;

const values = (matches: ReturnType<typeof linkedEdits>) =>
  matches.map((m) => [m.field.id, m.value]);

describe("linkedEdits", () => {
  it("matches whole tokens only", () => {
    const fields = [
      field("a", "372"),
      field("b", "372 website visitors"),
      field("c", "visited 372 times, then 372"),
      field("d", "1372 visitors"),
      field("e", "372.5 visitors"),
      field("f", "3,372 visitors"),
      field("g", "a372 and 372b"),
    ];
    expect(values(linkedEdits(fields, {}, "a", "372", "400"))).toEqual([
      ["b", "400 website visitors"],
      ["c", "visited 400 times, then 400"],
    ]);
  });

  it("handles regex special characters in the old value", () => {
    const fields = [field("a", "$1.2"), field("b", "Spent $1.2 and $1x2")];
    expect(values(linkedEdits(fields, {}, "a", "$1.2", "$9$&"))).toEqual([
      ["b", "Spent $9$& and $1x2"],
    ]);
  });

  it("matches unicode text and skips letters next to the value", () => {
    const fields = [
      field("a", "café"),
      field("b", "Un café frío, café2 cafés"),
    ];
    expect(values(linkedEdits(fields, {}, "a", "café", "té"))).toEqual([
      ["b", "Un té frío, café2 cafés"],
    ]);
  });

  it("never touches url fields and matches numbers exactly", () => {
    const fields = [
      field("a", "372", "number"),
      field("b", "https://example.com/372", "url"),
      field("c", "372", "number"),
      field("d", "3720", "number"),
      field("e", "372 visitors"),
    ];
    expect(values(linkedEdits(fields, {}, "a", "372", "400"))).toEqual([
      ["c", "400"],
      ["e", "400 visitors"],
    ]);
  });

  it("uses the edited value of a field that was already edited", () => {
    const fields = [field("a", "372"), field("b", "old"), field("c", "372 x")];
    const edits = { b: "now 372 here", c: "changed" };
    expect(values(linkedEdits(fields, edits, "a", "372", "400"))).toEqual([
      ["b", "now 400 here"],
    ]);
  });

  it("restoring an original only restores places that were edited", () => {
    const fields = [
      field("a", "372"),
      field("b", "372 visitors"),
      field("c", "400 impressions"),
    ];
    const edits = { a: "400", b: "400 visitors" };
    expect(values(linkedEdits(fields, edits, "a", "400", "372"))).toEqual([
      ["b", "372 visitors"],
    ]);
  });

  it("finds nothing for an empty or unchanged value", () => {
    const fields = [field("a", "x"), field("b", "  hello  ")];
    expect(linkedEdits(fields, {}, "a", "", "400")).toEqual([]);
    expect(linkedEdits(fields, {}, "a", "   ", "400")).toEqual([]);
    expect(linkedEdits(fields, {}, "a", "hello", "hello")).toEqual([]);
  });

  it("skips replacements that would exceed the character limit", () => {
    const fields = [field("a", "372"), field("b", `372 ${"x".repeat(3997)}`)];
    expect(linkedEdits(fields, {}, "a", "372", "4000")).toEqual([]);
  });
});

describe("linkedEdits review fixes", () => {
  it("matches before sentence punctuation but not inside numbers", () => {
    const fields = [
      field("a", "Acme"),
      field("b", "Prepared by Acme. Acme, Inc. and Acme.5"),
      field("c", "372"),
      field(
        "d",
        "We had 372. Then 372, and 372.5 and 3,372 and 1.372 and $.372",
      ),
    ];
    expect(values(linkedEdits(fields, {}, "a", "Acme", "Bolt"))).toEqual([
      ["b", "Prepared by Bolt. Bolt, Inc. and Acme.5"],
    ]);
    expect(values(linkedEdits(fields, {}, "c", "372", "400"))).toEqual([
      ["d", "We had 400. Then 400, and 372.5 and 3,372 and 1.372 and $.372"],
    ]);
  });

  it("changes chart numbers only to a valid number within their limit", () => {
    const fields = [
      field("t", "50"),
      field("n", "50", "number"),
      { ...field("m", "50", "number"), max: 100 },
    ];
    expect(values(linkedEdits(fields, {}, "t", "50", "fifty"))).toEqual([]);
    expect(values(linkedEdits(fields, {}, "t", "50", "200"))).toEqual([
      ["n", "200"],
    ]);
    expect(values(linkedEdits(fields, {}, "t", "50", " "))).toEqual([]);
    expect(values(linkedEdits(fields, {}, "t", "50", "60"))).toEqual([
      ["n", "60"],
      ["m", "60"],
    ]);
  });
});
