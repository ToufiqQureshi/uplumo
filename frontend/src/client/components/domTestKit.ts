import { act } from "react";

/** Helpers for dom tests of dialogs, which render outside the test's host. */
export function named(selector: string, name: string): HTMLElement {
  const found = [...document.body.querySelectorAll(selector)].find(
    (el) =>
      el.textContent?.trim() === name || el.getAttribute("aria-label") === name,
  );
  if (!(found instanceof HTMLElement)) {
    throw new Error(`no ${selector} named ${name}`);
  }
  return found;
}

export function buttonNamed(name: string): HTMLButtonElement {
  const found = named("button", name);
  if (!(found instanceof HTMLButtonElement))
    throw new Error(`${name} is not a button`);
  return found;
}

export function click(selector: string, name: string) {
  act(() => named(selector, name).click());
}

/** Types into a date input the way a person would, so React sees the change. */
export function type(name: string, value: string) {
  const input = named("input", name);
  if (!(input instanceof HTMLInputElement))
    throw new Error(`${name} is not an input`);
  act(() => {
    // React ignores a plain `input.value = ...`, so the native setter is used.
    /* oxlint-disable typescript-eslint(unbound-method) */
    const set = Object.getOwnPropertyDescriptor(
      HTMLInputElement.prototype,
      "value",
    )?.set;
    set?.call(input, value);
    /* oxlint-enable typescript-eslint(unbound-method) */
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
}
