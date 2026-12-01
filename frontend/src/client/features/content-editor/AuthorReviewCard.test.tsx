// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { FreeSeoEditorProvider } from "./FreeSeoEditorContext";
import { AuthorReviewCard } from "./FreeSeoPublishCards";

// The real Link needs a router; this stand-in renders the resolved href so the
// test checks the destination route and its project parameter.
vi.mock("@tanstack/react-router", () => ({
  Link: ({
    to,
    params,
    children,
    className,
  }: {
    to: string;
    params: { projectId: string };
    children: React.ReactNode;
    className?: string;
  }) => (
    <a href={to.replace("$projectId", params.projectId)} className={className}>
      {children}
    </a>
  ),
}));
vi.mock("./authorsApi", () => ({
  contentAuthorsQueryOptions: () => ({
    queryKey: ["authors-test"],
    queryFn: async () => [],
  }),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
let host: HTMLDivElement;
let root: Root;

beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
});

it("links to the Integrations settings page when there are no author profiles", async () => {
  await act(async () => {
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <FreeSeoEditorProvider onDraftFieldChange={() => undefined}>
          <AuthorReviewCard
            projectId="p1"
            isBusy={false}
            draft={{
              title: "",
              targetKeyword: "",
              slug: "",
              metaDescription: "",
              content: "",
            }}
          />
        </FreeSeoEditorProvider>
      </QueryClientProvider>,
    );
  });
  await vi.waitFor(() => expect(host.querySelector("a")).not.toBeNull());
  const link = host.querySelector("a");
  expect(link?.textContent).toBe("Integrations settings page");
  expect(link?.getAttribute("href")).toBe("/p/p1/settings/integrations");
});
