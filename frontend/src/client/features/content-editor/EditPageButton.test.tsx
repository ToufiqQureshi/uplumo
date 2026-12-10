// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { EditPageButton } from "./EditPageButton";
import { importPageDraft } from "./contentEditorApi";

const navigate = vi.hoisted(() => vi.fn());

vi.mock("@tanstack/react-router", () => ({ useNavigate: () => navigate }));
vi.mock("./contentEditorApi", () => ({ importPageDraft: vi.fn() }));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;

beforeEach(() => {
  navigate.mockReset();
  vi.mocked(importPageDraft).mockReset().mockResolvedValue({
    id: "d1",
    projectId: "p1",
    title: "Red shoes",
    targetKeyword: "",
    slug: "red",
    metaDescription: "",
    content: "Text",
    createdAt: "2026-12-07T00:00:00Z",
    updatedAt: "2026-12-07T00:00:00Z",
  });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
});

async function clickEdit(props: {
  keyword?: string;
  resolveKeyword?: () => Promise<string | undefined>;
}) {
  await act(async () => {
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <EditPageButton
          projectId="p1"
          url="https://example.com/red"
          {...props}
        />
      </QueryClientProvider>,
    );
  });
  await act(async () => host.querySelector("button")?.click());
}

it("opens the editor with the page's top search when none was given", async () => {
  const resolveKeyword = vi.fn().mockResolvedValue("red shoes");
  await clickEdit({ resolveKeyword });
  await vi.waitFor(() =>
    expect(navigate).toHaveBeenCalledWith({
      to: "/p/$projectId/content-editor",
      params: { projectId: "p1" },
      search: { draft: "d1", keyword: "red shoes" },
    }),
  );
  expect(resolveKeyword).toHaveBeenCalledTimes(1);
  expect(importPageDraft).toHaveBeenCalledTimes(1);
});

it("still opens the editor, without a keyword, when the lookup fails", async () => {
  await clickEdit({ resolveKeyword: () => Promise.reject(new Error("gsc")) });
  await vi.waitFor(() =>
    expect(navigate).toHaveBeenCalledWith({
      to: "/p/$projectId/content-editor",
      params: { projectId: "p1" },
      search: { draft: "d1" },
    }),
  );
});

it("never looks anything up when the caller already knows the keyword", async () => {
  const resolveKeyword = vi.fn().mockResolvedValue("other");
  await clickEdit({ keyword: "known", resolveKeyword });
  await vi.waitFor(() =>
    expect(navigate).toHaveBeenCalledWith({
      to: "/p/$projectId/content-editor",
      params: { projectId: "p1" },
      search: { draft: "d1", keyword: "known" },
    }),
  );
  expect(resolveKeyword).not.toHaveBeenCalled();
});
