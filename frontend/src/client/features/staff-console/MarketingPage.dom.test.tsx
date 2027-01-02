// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it } from "vitest";
import { MarketingPage } from "./MarketingPage";
import { marketingQueryOptions, type FunnelStep } from "./staffApi";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;

beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

function render(funnel: FunnelStep[]) {
  const client = new QueryClient({
    defaultOptions: { queries: { staleTime: Infinity, retry: false } },
  });
  client.setQueryData(marketingQueryOptions().queryKey, {
    funnel,
    foundVia: [],
    interests: [{ label: "Rank tracking", count: 30 }],
    workFor: [
      { label: "My clients", count: 20 },
      { label: "Not answered", count: 40 },
    ],
  });
  act(() =>
    root.render(
      <QueryClientProvider client={client}>
        <MarketingPage />
      </QueryClientProvider>,
    ),
  );
}

function cells(row: number) {
  const tr = host.querySelectorAll("tbody tr")[row];
  return [...(tr?.querySelectorAll("td") ?? [])].map((td) => td.textContent);
}

it("shows each group's share of its own signups", () => {
  render([
    { label: "Signed up", count: 50, last30Days: 10, agencies: 0 },
    { label: "Paid", count: 5, last30Days: 4, agencies: 0 },
  ]);
  expect(cells(0)).toEqual(["Signed up", "50 · 100%", "10 · 100%", "0"]);
  expect(cells(1)).toEqual(["Paid", "5 · 10%", "4 · 40%", "0"]);
  // Interests are a share of all 60 users, staff included, not of the funnel.
  expect(host.textContent).toContain("30 · 50%");
});

it("says there is no data before the first signup", () => {
  render([]);
  expect(host.querySelector("table")).toBeNull();
  expect(host.textContent).toContain("No data yet.");
});
