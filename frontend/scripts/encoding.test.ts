import { readdirSync, readFileSync } from "node:fs";
import { join, relative, resolve } from "node:path";
import { expect, it } from "vitest";

// UTF-8 text read as Windows-1252 and written back turns an ellipsis or a
// curly quote into three Latin-1 letters starting with an a-circumflex. It
// happened once (Rifza page, Dec 2026) and shipped to customers, so every
// source file is checked for the telltale sequences.
const repoRoot = resolve(import.meta.dirname, "../..");
const roots = ["frontend/src", "frontend/scripts", "backend"];
const skipDirs = new Set(["node_modules", ".git", "dist", "testdata"]);
const sourceFile = /\.(go|ts|tsx|md|html|sql|css)$/;
// An a-circumflex followed by a euro sign, or an A-tilde followed by a
// C1-range letter, is what the round trip leaves behind; neither appears in
// real English or Hindi text. Built from code points so this file is ASCII.
const mojibake = new RegExp(
  `${String.fromCharCode(0xe2, 0x20ac)}|${String.fromCharCode(0xc3)}[${String.fromCharCode(0x80)}-${String.fromCharCode(0xbf)}]`,
);

function files(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    if (entry.isDirectory()) {
      return skipDirs.has(entry.name) ? [] : files(join(dir, entry.name));
    }
    return sourceFile.test(entry.name) ? [join(dir, entry.name)] : [];
  });
}

it("has no text broken by a wrong-encoding round trip", () => {
  const broken = roots
    .flatMap((root) => files(join(repoRoot, root)))
    .filter((file) => mojibake.test(readFileSync(file, "utf8")))
    .map((file) => relative(repoRoot, file));
  expect(broken).toEqual([]);
}, 30_000);
