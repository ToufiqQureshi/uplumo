import type { CheckActionKind } from "./editor-actions";
import { SCORING_RULES } from "./scoring-config";

// Small DOM handles for jumping around the editor page. The editor, the
// search-description field and the publish card are separate components, so
// they find each other by id instead of sharing refs through the page.
export const PUBLISH_SECTION_ID = "editor-publish-section";
const SEARCH_DESCRIPTION_ID = "content-draft-meta";
const TITLE_ID = "content-draft-title";
const EDITOR_HEADINGS = ".ProseMirror h1, .ProseMirror h2, .ProseMirror h3";

/** The element may mount a frame or two after a tab switch; wait briefly. */
function whenPresent(
  find: () => HTMLElement | null,
  done: (el: HTMLElement) => void,
  tries = 12,
) {
  const el = find();
  if (el) return done(el);
  if (tries > 0)
    requestAnimationFrame(() => whenPresent(find, done, tries - 1));
}

const center = (el: HTMLElement) =>
  el.scrollIntoView({ block: "center", behavior: "smooth" });

/** Scrolls the n-th heading (H1-H3, in order) of the article into view. */
export function scrollToHeading(index: number) {
  const heading =
    document.querySelectorAll<HTMLElement>(EDITOR_HEADINGS)[index];
  if (heading) center(heading);
}

export function showPublishTab(setTab: (tab: "publish") => void) {
  setTab("publish");
  scrollToPublishSection();
}

function scrollToPublishSection() {
  whenPresent(
    () => document.getElementById(PUBLISH_SECTION_ID),
    (el) => el.scrollIntoView({ block: "start", behavior: "smooth" }),
  );
}

function openSearchDescription() {
  const field = document.getElementById(SEARCH_DESCRIPTION_ID);
  if (!field) return;
  const details = field.closest("details");
  if (details) details.open = true;
  center(field);
  field.focus({ preventScroll: true });
}

function focusTitle() {
  const field = document.getElementById(TITLE_ID);
  if (!field) return;
  center(field);
  field.focus({ preventScroll: true });
}

/** Scrolls to the first article image whose alt text is too short. */
function scrollToWeakImage() {
  const images = [
    ...document.querySelectorAll<HTMLImageElement>(".ProseMirror img"),
  ];
  const weak = images.find(
    (img) => img.alt.trim().length < SCORING_RULES.altText.minChars,
  );
  const target = weak ?? images[0];
  if (target) center(target);
}

/** Runs the action behind a check's button (anything except AI writing). */
export function runCheckAction(
  kind: Exclude<CheckActionKind, "write">,
  openPublishTab: () => void,
) {
  if (kind === "publish-tab") {
    openPublishTab();
    scrollToPublishSection();
  } else if (kind === "search-description") openSearchDescription();
  else if (kind === "title") focusTitle();
  else scrollToWeakImage();
}
