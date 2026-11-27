// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, createElement } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import {
  trackingApi,
  type TrackingConfig,
} from "@/client/features/ai-search/trackingApi";
import { useLatestAnswers } from "./useLatestAnswers";

vi.mock("@/client/features/ai-search/trackingApi", () => ({
  trackingKey: (id: string) => ["ai-tracking", id],
  trackingApi: { state: vi.fn(), answers: vi.fn() },
}));

const config = (brand: string, domain: string): TrackingConfig => ({
  brand,
  domain,
  competitors: [],
  prompts: [],
  engines: ["chat_gpt"],
  locationCode: 2616,
  languageCode: "pl",
  interval: "weekly",
  enabled: false,
  maxCreditsPerRun: 10,
});

// Today's setup can name another brand than the check being shown: the
// check is read with the brand and site it ran for, the schedule with today's.
it("reads the latest run with the brand it checked, not today's setup", async () => {
  const checked = config("Cali w Mące", "caliwmace.pl");
  const today = { ...config("Uplumo", "uplumo.com"), enabled: true };
  vi.mocked(trackingApi.state).mockResolvedValue({
    configuration: today,
    nextCheckAt: null,
    providerConfigured: true,
    visibility: null,
    maxPrompts: 30,
    runs: [
      {
        id: "r1",
        configuration: checked,
        scopeKey: "s",
        trigger: "manual",
        status: "completed",
        errorCode: "",
        createdAt: "2026-11-10T10:00:00Z",
        finishedAt: null,
        completed: 1,
        failed: 0,
        answered: 1,
        mentioned: 1,
        cited: 0,
        refundedCredits: 0,
      },
    ],
  });
  vi.mocked(trackingApi.answers).mockResolvedValue([]);
  let seen: ReturnType<typeof useLatestAnswers> | undefined;
  function Probe() {
    seen = useLatestAnswers("p1");
    return null;
  }
  const root = createRoot(document.createElement("div"));
  const client = new QueryClient();
  await act(async () => {
    root.render(
      createElement(QueryClientProvider, { client }, createElement(Probe)),
    );
  });
  await vi.waitFor(() => expect(seen?.isPending).toBe(false));
  expect(seen?.configuration?.brand).toBe("Cali w Mące");
  expect(seen?.schedule?.brand).toBe("Uplumo");
  expect(seen?.schedule?.enabled).toBe(true);
  act(() => root.unmount());
});
