// @vitest-environment happy-dom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { CopiedTextCard } from "./CopiedTextCard";
import type { SearchBrief } from "./contentEditorApi";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const copied =
  "Small agencies track their clients rankings every single week without spreadsheets or manual exports.";

function render(brief: SearchBrief | null, onOpenBrief = vi.fn()) {
  const host = document.createElement("div");
  const root = createRoot(host);
  act(() =>
    root.render(
      <CopiedTextCard
        brief={brief}
        content={`## Tracking\n\n${copied}\n\nOur own words about a Pune bakery and forty landing pages tested last monsoon.`}
        onOpenBrief={onOpenBrief}
      />,
    ),
  );
  return { host, unmount: () => act(() => root.unmount()) };
}

it("asks for the search brief when there is none", () => {
  const open = vi.fn();
  const { host, unmount } = render(null, open);
  expect(host.textContent).toContain("Build the search brief first");
  act(() => host.querySelector("button")?.click());
  expect(open).toHaveBeenCalledOnce();
  unmount();
});

it("names the top page that carries a sentence of the draft", () => {
  const brief: SearchBrief = {
    keyword: "rank tracking",
    locationCode: 2356,
    languageCode: "en",
    fetchedAt: "2026-12-19T10:00:00Z",
    questions: [],
    competitors: [
      {
        url: "https://copier.example/post",
        title: "Copier post",
        text: copied,
        headings: [],
        wordCount: 15,
        citedByAI: false,
      },
      {
        url: "https://clean.example/",
        title: "Clean",
        text: "Unrelated text.",
        headings: [],
        wordCount: 2,
        citedByAI: false,
      },
    ],
    terms: [],
    subtopics: [],
    serpRead: true,
    aiOverview: null,
    featuredSnippet: null,
    relatedSearches: [],
    serpFeatures: [],
  };
  const { host, unmount } = render(brief);
  expect(host.textContent).toContain("1 of 2 sentences found on top pages");
  expect(host.textContent).toContain("copier.example · 1 sentence");
  expect(host.textContent).toContain(copied);
  expect(host.textContent).not.toContain("clean.example");
  expect(host.textContent).toContain("2 top Google pages");
  unmount();
});
