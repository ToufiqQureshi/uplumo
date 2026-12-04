import type { ContentEdits, ReportContent } from "./reportBuilderApi";

export const MAX_CHARS = 4000;
export type Field = ReportContent["fields"][number];
export type Match = { field: Field; value: string };

const escapeRegExp = (text: string) =>
  text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

/**
 * Other fields in the report that still show `oldValue` after a field changed
 * from it to `newValue`, with the text they would have once changed. Only whole
 * tokens match, so 372 never matches inside 1372, 372.5 or 3,372, but does
 * before sentence punctuation ("372."). Chart numbers change only to a valid number.
 */
export function linkedEdits(
  fields: Field[],
  edits: ContentEdits,
  changedId: string,
  oldValue: string,
  newValue: string,
): Match[] {
  const from = oldValue.trim();
  if (!from || oldValue === newValue) return [];
  const token = new RegExp(
    `(?<![\\p{L}\\p{N}]|\\p{N}[.,])${escapeRegExp(from)}(?![\\p{L}\\p{N}]|[.,]\\p{N})`,
    "gu",
  );
  const n = newValue.trim() === "" ? Number.NaN : Number(newValue);
  const matches: Match[] = [];
  for (const field of fields) {
    if (field.id === changedId || field.kind === "url") continue;
    const current = edits[field.id] ?? field.value;
    const value =
      field.kind === "number"
        ? current.trim() === from && n >= 0 && n <= (field.max ?? Infinity)
          ? newValue
          : current
        : current.replace(token, () => newValue);
    if (value !== current && value.length <= MAX_CHARS)
      matches.push({ field, value });
  }
  return matches;
}
