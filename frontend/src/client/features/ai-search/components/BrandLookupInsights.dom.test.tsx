// @vitest-environment happy-dom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { brandLookupResultSchema } from "@/types/schemas/ai-search";
import { BrandLookupInsights } from "./BrandLookupInsights";

vi.mock("@tanstack/react-router", () => ({
  Link: () => null,
}));

it("does not list a cited domain as search-only when it is past the citation display limit", async () => {
  const site = (domain: string) => ({
    domain,
    mentions: 1,
    aiSearchVolume: null,
  });
  const ninth = "ninth-citation.example";
  const searchOnly = "search-only.example";
  const result = brandLookupResultSchema.parse({
    query: "target.example",
    detectedTargetType: "domain",
    resolvedTarget: "target.example",
    fetchedAt: "2026-12-12T00:00:00Z",
    hasData: true,
    totalMentions: 1,
    totalAiSearchVolume: null,
    perPlatform: [],
    shareOfVoice: null,
    topPages: [],
    topQueries: [],
    monthlyVolume: [],
    sourceSites: [
      ...Array.from({ length: 8 }, (_, i) => site(`cited-${i}.example`)),
      site(ninth),
    ],
    retrievedSites: [site(ninth), site(searchOnly)],
  });
  const host = document.createElement("div");
  const root = createRoot(host);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  try {
    await act(async () => {
      root.render(<BrandLookupInsights result={result} projectId="test" />);
    });
    const sections = Array.from(host.querySelectorAll("section"));
    const cited = sections.find((section) =>
      section.textContent?.includes("Sites cited in AI answers"),
    );
    const search = sections.find((section) =>
      section.textContent?.includes("Sites in ChatGPT search results"),
    );
    expect(cited?.querySelectorAll("li")).toHaveLength(8);
    expect(search?.textContent).toContain(searchOnly);
    expect(search?.textContent).not.toContain(ninth);
  } finally {
    await act(async () => root.unmount());
    vi.unstubAllGlobals();
  }
});
