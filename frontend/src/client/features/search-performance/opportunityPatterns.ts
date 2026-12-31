export type PatternMode =
  | "contains"
  | "exact"
  | "starts"
  | "ends"
  | "detailed"
  | "pdf"
  | "regex";

export function opportunityPattern(mode: PatternMode, input: string): string {
  if (mode === "detailed") return String.raw`^\S+(\s+\S+){3,}$`;
  if (mode === "pdf") return String.raw`(?i)\.pdf([?#]|$)`;
  if (mode === "regex") return input.trim();
  const values = input
    .split(",")
    .map((value) => value.trim())
    .filter(Boolean);
  if (values.length === 0) return "";
  const alternatives = [...new Set(values)].map((value) =>
    value.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&"),
  );
  const pattern = `(?:${alternatives.join("|")})`;
  switch (mode) {
    case "exact":
      return `^${pattern}$`;
    case "starts":
      return `^${pattern}`;
    case "ends":
      return `${pattern}$`;
    default:
      return `(?i)${pattern}`;
  }
}
