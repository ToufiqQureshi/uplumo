// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ContentEditorPage } from "./ContentEditorPage";
import type { ContentDraft } from "./contentEditorApi";
import type { ContentDraftInput } from "./scoring";

// The parts around the save logic; their own tests cover them.
const parts = vi.hoisted(() => ({
  save: vi.fn<
    (input: {
      data: ContentDraftInput & { id?: string };
    }) => Promise<ContentDraft>
  >(),
  title: "",
  change: (_field: keyof ContentDraftInput, _value: string) => {},
  restore: (_saved: ContentDraft) => {},
}));
vi.mock("./contentEditorApi", async (original) => ({
  ...(await original<object>()),
  listContentDrafts: () => Promise.resolve([]),
  saveContentDraft: parts.save,
}));
vi.mock("@/client/features/projects/projectQueries", () => ({
  projectsQueryOptions: () => ({
    queryKey: ["projects"],
    queryFn: () => Promise.resolve([]),
  }),
}));
vi.mock("./ArticleComposer", () => ({
  ArticleComposer: (props: {
    draft: ContentDraftInput;
    onChange: typeof parts.change;
  }) => {
    parts.title = props.draft.title;
    parts.change = props.onChange;
    return null;
  },
}));
vi.mock("./ContentEditorSidePanel", () => ({
  ContentEditorSidePanel: () => null,
}));
vi.mock("./useLinkedDraft", () => ({
  useLinkedDraft: (props: { onRestore: typeof parts.restore }) => {
    parts.restore = props.onRestore;
    return { query: {}, leaveDialog: null };
  },
}));

const type = (field: keyof ContentDraftInput, value: string) =>
  act(() => parts.change(field, value));
const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
const stored = (over: Partial<ContentDraft>): ContentDraft => ({
  id: "draft-a",
  projectId: "p",
  title: "",
  targetKeyword: "",
  slug: "",
  metaDescription: "",
  content: "",
  createdAt: "2027-01-02T00:00:00Z",
  updatedAt: "2027-01-02T00:00:00Z",
  ...over,
});

let root: Root;
beforeEach(async () => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  vi.useFakeTimers();
  parts.save.mockReset();
  root = createRoot(document.createElement("div"));
  act(() =>
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <ContentEditorPage projectId="p" onDraftIdChange={() => {}} />
      </QueryClientProvider>,
    ),
  );
  await wait(1);
});
afterEach(() => {
  act(() => root.unmount());
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

// The server trims fields. Taking its copy back while the writer paused
// after a space turned "Best shoes for" into "Best shoesfor".
it("keeps the space the writer just typed when an autosave returns", async () => {
  parts.save.mockResolvedValue(stored({ title: "Best shoes" }));
  type("title", "Best shoes ");
  await wait(3_000);
  expect(parts.save).toHaveBeenCalledOnce();
  expect(parts.title).toBe("Best shoes ");
  // Nothing changed since, so nothing is saved again.
  await wait(30_000);
  expect(parts.save).toHaveBeenCalledOnce();
  type("title", "Best shoes for");
  await wait(3_000);
  expect(parts.save.mock.lastCall?.[0].data).toMatchObject({
    id: "draft-a",
    title: "Best shoes for",
  });
});

// A slow save of one draft that answered after another was opened pointed
// the editor back at the first, and the next autosave overwrote it.
it("never writes an opened draft over the one that was still saving", async () => {
  let answer: ((saved: ContentDraft) => void) | undefined;
  parts.save.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));
  type("title", "Draft A");
  await wait(3_000);
  const b = stored({ id: "draft-b", title: "Draft B" });
  act(() => parts.restore(b));
  act(() => answer?.(stored({ title: "Draft A" })));
  await wait(1);
  expect(parts.title).toBe("Draft B");

  parts.save.mockResolvedValue(b);
  type("title", "Draft B, edited");
  await wait(3_000);
  expect(parts.save.mock.lastCall?.[0].data).toMatchObject({
    id: "draft-b",
    title: "Draft B, edited",
  });
});
