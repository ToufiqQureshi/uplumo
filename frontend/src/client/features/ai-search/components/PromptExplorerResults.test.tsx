import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { promptExplorerResultSchema } from "@/types/schemas/ai-search";
import { PromptExplorerResults } from "./PromptExplorerResults";

vi.mock("@/client/features/ai-search/components/MarkdownAnswer", () => ({
  MarkdownAnswer: ({ text }: { text: string }) => text,
}));

function render(pagesRead: unknown, highlightBrand: string | null) {
  const result = promptExplorerResultSchema.parse({
    prompt: "best resort in goa",
    highlightBrand,
    fetchedAt: "2026-12-11T09:00:00.000Z",
    results: [
      {
        status: "success",
        model: "chat_gpt",
        modelName: "gpt-5",
        text: "Try Blue Peak.",
        citations: [],
        fanOutQueries: [],
        ...(pagesRead === undefined ? {} : { pagesRead }),
        brandMentioned: false,
        outputTokens: 12,
        webSearch: true,
        webSearchCountryCode: null,
      },
    ],
  });
  return renderToStaticMarkup(<PromptExplorerResults result={result} />);
}

const page = (url: string, title: string) => ({
  url,
  domain: new URL(url).hostname,
  title,
});

describe("PromptExplorerResults pages read", () => {
  it("hides the list when no search result was left uncited, or the answer predates it", () => {
    expect(render([], "Lakeview")).not.toContain("not cited in this answer");
    expect(render(undefined, "Lakeview")).not.toContain(
      "not cited in this answer",
    );
  });

  it("flags a search result about the brand without claiming the model read it", () => {
    const html = render(
      [
        page("https://lakeviewstays.example/goa", "Rooms in Goa"),
        page("https://travelblog.example/goa", "Goa guide"),
      ],
      "lakeview",
    );
    expect(html).toContain("Search results not cited in this answer (2)");
    expect(html).toContain("A result mentions lakeview");
    expect(html).toContain('href="https://travelblog.example/goa"');
  });

  it("gives the plain lead when none of the pages is the brand's", () => {
    const html = render(
      [page("https://travelblog.example/goa", "")],
      "lakeview",
    );
    expect(html).toContain("That does not mean the model opened or read them");
    expect(html).toContain("travelblog.example/goa");
  });

  it("refuses a page link that is not http", () => {
    expect(() => render([page("javascript:alert(1)", "x")], null)).toThrow();
  });
});
