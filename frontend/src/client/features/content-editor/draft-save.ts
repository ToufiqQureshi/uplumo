import type { ContentDraftInput } from "./scoring";

/**
 * True when two drafts are identical. Saving never locks the editor's fields,
 * so the page compares what it last sent with what is on screen to know
 * whether anything is unsaved.
 */
export const sameDraft = (a: ContentDraftInput, b: ContentDraftInput) =>
  JSON.stringify(a) === JSON.stringify(b);
