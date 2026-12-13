import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { runInNewContext } from "node:vm";
import { describe, expect, it } from "vitest";

// The app's inline script in index.html picks the theme before first paint.
// (The public site's theme.js is covered in scripts/public-theme.test.ts.)
const appScript = (() => {
  const html = readFileSync(resolve(__dirname, "../../../index.html"), "utf8");
  const match =
    /<script>\s*(\(\(\) => \{[\s\S]*?theme-preference[\s\S]*?\}\)\(\);)\s*<\/script>/.exec(
      html,
    );
  if (!match) throw new Error("theme script not found in index.html");
  return match[1];
})();

function run(script: string, stored: string | null, deviceDark: boolean) {
  const attrs: Record<string, string> = {};
  const documentElement = {
    setAttribute: (k: string, v: string) => (attrs[k] = v),
  };
  const window = {
    localStorage: { getItem: () => stored, setItem: () => {} },
    matchMedia: (q: string) => ({
      matches: q.includes("dark") ? deviceDark : !deviceDark,
      addEventListener: () => {},
    }),
    addEventListener: () => {},
  };
  const document = {
    documentElement,
    querySelector: () => null,
    getElementById: () => null,
    addEventListener: () => {},
  };
  runInNewContext(script, { window, document });
  return attrs["data-theme"];
}

describe("app theme before first paint", () => {
  it.each([
    ["new visitor on a dark device gets light", null, true, "uplumo"],
    ["new visitor on a light device gets light", null, false, "uplumo"],
    ["unknown stored value gets light", "blue", true, "uplumo"],
    ["chosen dark stays dark", "dark", false, "uplumo-dark"],
    ["chosen light stays light", "light", true, "uplumo"],
    ["chosen system follows a dark device", "system", true, "uplumo-dark"],
    ["chosen system follows a light device", "system", false, "uplumo"],
  ])("%s", (_, stored, deviceDark, want) => {
    expect(run(appScript, stored, deviceDark)).toBe(want);
  });
});
