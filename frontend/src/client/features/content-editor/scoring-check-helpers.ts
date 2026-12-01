import type { TextContext } from "./scoring-context";
import { makeScoreCheck as check, type ScoreCheck } from "./scoring-utils";

export const plural = (n: number, one: string, many = `${one}s`) =>
  `${n} ${n === 1 ? one : many}`;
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
