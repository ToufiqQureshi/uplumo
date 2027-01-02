import { readFileSync } from "node:fs";
import { expect, it } from "vitest";
import { z } from "zod";
import { scoreContent } from "./scoring";
import { countWords } from "./scoring-text";
import { base, find } from "./scoring-test-helpers";

// The server's tests read the same files (stuffing_test.go), so the editor
// never allows a publish the server refuses, and its FAQ check accepts the
// titles the server builds FAQ structured data from.
const shared = (name: string): unknown =>
  JSON.parse(
    readFileSync(
      new URL(
        `../../../../../backend/internal/sitepublish/testdata/${name}.json`,
        import.meta.url,
      ),
      "utf8",
    ),
  );
const cases = z
  .array(
    z.object({
      name: z.string(),
      topics: z.string(),
      body: z.string(),
      stuffed: z.boolean(),
    }),
  )
  .nonempty()
  .parse(shared("stuffing"));
const faqTitles = Object.entries(
  z.record(z.string(), z.boolean()).parse(shared("faq_titles")),
);

it.each(faqTitles)("FAQ title %j", (title, accepted) => {
  const content = `## ${title}\n\n### Is it hard?\n\nNo, most people learn the basic steps in a few hours.`;
  expect(find("aeo", "faq", content).passed).toBe(accepted);
});

it.each(cases)("stuffing: $name", ({ topics, body, stuffed }) => {
  for (const mode of ["seo", "aeo"] as const)
    expect(
      scoreContent(mode, { ...base, targetKeyword: topics, content: body })
        .blocksPublish,
    ).toBe(stuffed);
});

// The same counts as TestCountWords in brief_terms_test.go.
it.each([
  ["", 0],
  ["Don't stop, state-of-the-art", 3],
  ["तकनीकी एसईओ क्या है?", 4],
  ["検索エンジン", 3],
  ["技術的なSEO", 3],
])("counts the words in %j", (text, words) => {
  expect(countWords(text)).toBe(words);
});
