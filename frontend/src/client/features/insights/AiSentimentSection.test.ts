// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, createElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type {
  TrackingAnswer,
  TrackingConfig,
} from "@/client/features/ai-search/trackingApi";
import { AiSentimentSection } from "./AiSentimentSection";
import { insightsApi } from "./insightsApi";
import { useLatestAnswers } from "./useLatestAnswers";

vi.mock("./useLatestAnswers", () => ({ useLatestAnswers: vi.fn() }));
vi.mock("./insightsApi", () => ({
  insightsApi: { classifySentiment: vi.fn() },
}));
vi.mock("./AiAction", () => ({
  AiAction: () => null,
  InsightCard: ({
    headline,
    children,
  }: {
    headline: React.ReactNode;
    children: React.ReactNode;
  }) => createElement("div", null, headline, children),
  MaxAiCredits: () => null,
}));
vi.mock("@/client/features/ai-search/EngineName", () => ({
  EngineName: () => null,
}));

function answer(
  id: string,
  named: boolean,
  extra: Partial<TrackingAnswer> = {},
): TrackingAnswer {
  return {
    id,
    prompt: `q-${id}`,
    topic: "",
    engine: "chat_gpt",
    status: "completed",
    answer: "Some answer text.",
    errorCode: "",
    collectedAt: null,
    citations: [],
    brands: [
      {
        name: "Café Łódź",
        domain: "cafe.example",
        mentioned: named,
        cited: false,
      },
    ],
    recommended: [],
    sentiment: "",
    sentimentQuote: "",
    sentimentReason: "",
    details: {
      searchQueries: [],
      searchResults: [],
      ads: [],
      businesses: [],
      products: [],
      googleResults: [],
    },
    ...extra,
  } as TrackingAnswer;
}

const configuration: TrackingConfig = {
  brand: "Café Łódź",
  domain: "cafe.example",
  competitors: [],
  prompts: [],
  engines: ["chat_gpt"],
  locationCode: 2616,
  languageCode: "pl",
  interval: "weekly",
  enabled: true,
  maxCreditsPerRun: 10,
};

function latest(answers: TrackingAnswer[]) {
  vi.mocked(useLatestAnswers).mockReturnValue({
    isPending: false,
    isError: false,
    configuration,
    schedule: configuration,
    maxPrompts: 30,
    run: {
      id: "run-1",
      configuration,
      scopeKey: "s",
      trigger: "manual",
      status: "completed",
      errorCode: "",
      createdAt: "2026-11-20T10:00:00Z",
      finishedAt: null,
      completed: answers.length,
      failed: 0,
      answered: answers.length,
      mentioned: 0,
      cited: 0,
      refundedCredits: 0,
    },
    answers,
  });
}

let container: HTMLDivElement;
let root: Root;

beforeEach(() => {
  vi.mocked(insightsApi.classifySentiment).mockReset();
  container = document.createElement("div");
  document.body.append(container);
  root = createRoot(container);
});

afterEach(() => {
  act(() => root.unmount());
  container.remove();
});

function render() {
  const client = new QueryClient();
  act(() =>
    root.render(
      createElement(
        QueryClientProvider,
        { client },
        createElement(AiSentimentSection, { projectId: "p1" }),
      ),
    ),
  );
}

it("counts only the answers that name the brand, and buys nothing on load", () => {
  latest([
    answer("a", true),
    answer("b", false),
    answer("c", false),
    answer("d", false),
    answer("e", false),
    answer("f", false),
  ]);
  render();
  const button = container.querySelector("button");
  expect(button?.textContent).toContain("Read 1 answer that names you");
  expect(container.textContent).toContain("1 answer names Café Łódź");
  expect(insightsApi.classifySentiment).not.toHaveBeenCalled();
});

it("hides itself when no answer names the brand and none is classified", () => {
  latest([answer("a", false), answer("b", false)]);
  render();
  expect(container.textContent).toBe("");
});

it("ignores failed and empty answers in the count", () => {
  latest([
    answer("a", true),
    answer("b", true, { status: "failed" }),
    answer("c", true, { answer: "  " }),
    answer("d", true, { sentiment: "positive" }),
  ]);
  render();
  expect(container.querySelector("button")?.textContent).toContain(
    "Read 1 answer that names you",
  );
});
