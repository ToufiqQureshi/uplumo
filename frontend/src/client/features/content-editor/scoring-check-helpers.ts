import type { TextContext } from "./scoring-context";
import { makeScoreCheck as check, type ScoreCheck } from "./scoring-utils";

export const plural = (n: number, one: string, many = `${one}s`) =>
  `${n} ${n === 1 ? one : many}`;
/** The first few items, then how many more there are. */
export const listed = (items: string[]) =>
  items.length > 4
    ? `${items.slice(0, 4).join(", ")} and ${items.length - 4} more`
    : items.join(", ");
export const round1 = (n: number) => Math.round(n * 10) / 10;

// Checks that read English wording step aside for other languages instead of
// failing them, and an empty body is a plain "write something first".
export function languageGate(
  ctx: TextContext,
  id: string,
  label: string,
  weight: number,
  need: "english" | "spaced",
): ScoreCheck | undefined {
  if (!ctx.hasText) return check(id, label, "No article text yet.", weight, 0);
  if (need === "english" && !ctx.language.english)
    return check(
      id,
      label,
      "Not counted for this language: this check uses English wording rules.",
      0,
      0,
    );
  if (need === "spaced" && !ctx.language.spaced)
    return check(
      id,
      label,
      "Not counted for this language: word counts do not work for its script.",
      0,
      0,
    );
  return undefined;
}
