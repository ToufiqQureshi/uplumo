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
  it("hides the list when AI read nothing it left out, or the answer predates it", () => {
    expect(render([], "Lakeview")).not.toContain("did not cite");
    expect(render(undefined, "Lakeview")).not.toContain("did not cite");
  });

  it("says AI read the brand's page and still quoted others", () => {
    const html = render(
      [
        page("https://lakeviewstays.example/goa", "Rooms in Goa"),
        page("https://travelblog.example/goa", "Goa guide"),
      ],
      "lakeview",
    );
    expect(html).toContain("Pages AI read but did not cite (2)");
    expect(html).toContain("AI read a page about lakeview");
    expect(html).toContain('href="https://travelblog.example/goa"');
  });

  it("gives the plain lead when none of the pages is the brand's", () => {
    const html = render(
      [page("https://travelblog.example/goa", "")],
      "lakeview",
    );
    expect(html).toContain("quoted other pages instead");
    expect(html).toContain("travelblog.example/goa");
  });

  it("refuses a page link that is not http", () => {
    expect(() => render([page("javascript:alert(1)", "x")], null)).toThrow();
  });
});
