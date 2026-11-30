// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  PUBLISH_SECTION_ID,
  runCheckAction,
  scrollToHeading,
  showPublishTab,
} from "./editor-dom";

let scrolled: HTMLElement[];
beforeEach(() => {
  scrolled = [];
  HTMLElement.prototype.scrollIntoView = vi.fn(function (this: HTMLElement) {
    scrolled.push(this);
  });
});
afterEach(() => {
  document.body.innerHTML = "";
});

describe("scrollToHeading", () => {
  it("scrolls to the nth h1-h3 inside the editor, not a heading elsewhere", () => {
    document.body.innerHTML = `<h2 id="outside">Side panel</h2>
      <div class="ProseMirror"><h1 id="a">A</h1><p>x</p><h2 id="b">B</h2><h4 id="d">D</h4><h3 id="c">C</h3></div>`;
    scrollToHeading(2);
    expect(scrolled.map((el) => el.id)).toEqual(["c"]);
  });
  it("does nothing for an index past the last heading", () => {
    document.body.innerHTML = `<div class="ProseMirror"><h2>A</h2></div>`;
    scrollToHeading(5);
    expect(scrolled).toEqual([]);
  });
});

describe("scrollToPublishSection", () => {
  it("scrolls to the section when the Publish tab is already open", () => {
    document.body.innerHTML = `<div id="${PUBLISH_SECTION_ID}"></div>`;
    showPublishTab(vi.fn());
    expect(scrolled.map((el) => el.id)).toEqual([PUBLISH_SECTION_ID]);
  });
  it("waits for the section to mount after a tab switch", async () => {
    showPublishTab(vi.fn());
    expect(scrolled).toEqual([]);
    const section = document.createElement("div");
    section.id = PUBLISH_SECTION_ID;
    document.body.append(section);
    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(scrolled).toEqual([section]);
  });
});

describe("runCheckAction", () => {
  it("opens the Publish tab and scrolls to it", () => {
    document.body.innerHTML = `<div id="${PUBLISH_SECTION_ID}"></div>`;
    const open = vi.fn();
    runCheckAction("publish-tab", open);
    expect(open).toHaveBeenCalledOnce();
    expect(scrolled).toHaveLength(1);
  });
  it("opens the Google details and focuses the search description", () => {
    document.body.innerHTML = `<details><summary>How it looks on Google</summary><textarea id="content-draft-meta"></textarea></details>`;
    const open = vi.fn();
    runCheckAction("search-description", open);
    expect(document.querySelector("details")?.open).toBe(true);
    expect(document.activeElement?.id).toBe("content-draft-meta");
    expect(open).not.toHaveBeenCalled();
  });
  it("focuses the title field", () => {
    document.body.innerHTML = `<input id="content-draft-title" />`;
    runCheckAction("title", vi.fn());
    expect(document.activeElement?.id).toBe("content-draft-title");
  });
  it("scrolls to the first image with too short alt text", () => {
    document.body.innerHTML = `<div class="ProseMirror"><img id="ok" alt="A detailed chart of results"><img id="bad" alt="x"></div>`;
    runCheckAction("image-alt", vi.fn());
    expect(scrolled.map((el) => el.id)).toEqual(["bad"]);
  });
  it("does not throw when the target is not on the page", () => {
    expect(() => runCheckAction("search-description", vi.fn())).not.toThrow();
    expect(() => runCheckAction("image-alt", vi.fn())).not.toThrow();
  });
});
