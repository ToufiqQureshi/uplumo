// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it } from "vitest";
import { PayoutsPage } from "./PayoutsPage";
import { payoutsQueryOptions, type StaffPayout } from "./staffApi";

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

function render(shortBy: number) {
  const payout: StaffPayout = {
    id: "w1",
    currency: "USD",
    amount: 6210,
    status: "requested",
    createdAt: "2026-12-31T00:00:00Z",
    organizationId: "org",
    workspace: "Acme",
    ownerEmail: "owner@example.test",
    payoutDetails: "paypal: owner@example.test",
    shortBy,
  };
  const client = new QueryClient({
    defaultOptions: { queries: { staleTime: Infinity, retry: false } },
  });
  client.setQueryData(payoutsQueryOptions().queryKey, {
    withdrawals: [payout],
  });
  act(() =>
    root.render(
      <QueryClientProvider client={client}>
        <PayoutsPage />
      </QueryClientProvider>,
    ),
  );
}

it("warns staff not to pay a request a refund left short", () => {
  render(2070);
  expect(host.textContent).toContain("Do not pay");
  expect(host.textContent).toContain("20.70");
});

it("shows no warning when the wallet covers the request", () => {
  render(0);
  expect(host.textContent).toContain("62.10");
  expect(host.textContent).not.toContain("Do not pay");
});
