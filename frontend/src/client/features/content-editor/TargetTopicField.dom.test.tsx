// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { TargetTopicField } from "./TargetTopicField";

let host: HTMLElement;
let root: Root;
const onChange = vi.fn<(value: string) => void>();

beforeEach(() => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

const show = (value: string) =>
  act(() =>
    root.render(
      <TargetTopicField value={value} disabled={false} onChange={onChange} />,
    ),
  );
const input = () => host.querySelector("input")!;
const type = (value: string) =>
  act(() => {
    Object.getOwnPropertyDescriptor(
      HTMLInputElement.prototype,
      "value",
    )!.set!.call(input(), value);
    input().dispatchEvent(new Event("input", { bubbles: true }));
  });

it("adds topics typed with a comma, without duplicates", () => {
  show("SEO");
  type("seo, content strategy");
  expect(onChange).toHaveBeenCalledExactlyOnceWith("SEO, content strategy");
  expect(input().value).toBe("");
});

// The server accepts 120 characters for the whole list. A longer one made
// every later save of the draft fail.
it("keeps a topic that would make the list too long in the box", () => {
  show("a".repeat(100));
  type(`${"b".repeat(19)},`);
  expect(onChange).not.toHaveBeenCalled();
  expect(input().value).toBe("b".repeat(19));
  expect(host.querySelector("[role=alert]")?.textContent).toContain("120");
  type(`${"b".repeat(18)},`);
  expect(onChange).toHaveBeenCalledExactlyOnceWith(
    `${"a".repeat(100)}, ${"b".repeat(18)}`,
  );
});
