import type { getSearchPerformanceBreakdown } from "@/client/features/search-performance/searchPerformanceApi";

export type BreakdownResult = Extract<
  Awaited<ReturnType<typeof getSearchPerformanceBreakdown>>,
  { connected: true }
>;
export type BreakdownRow = BreakdownResult["rows"][number];

/** Google's raw value as light words: `AMP_BLUE_LINK` becomes "AMP blue
 *  link", `richCard` becomes "Rich card". Short all-capital words (AMP, FAQ)
 *  stay capitals. No lookup table: a value Google adds later still reads. */
export function humanizeKey(key: string): string {
  const words = key
    .replace(/([a-z0-9])([A-Z])/g, "$1_$2")
    .split(/[_\s]+/)
    .filter(Boolean)
    .map((word) =>
      word.length <= 3 && word === word.toUpperCase()
        ? word
        : word.toLowerCase(),
    )
    .join(" ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** Share of clicks from searches Google calls branded, as one plain line.
 *  Null when there is no branded row or no clicks, so nothing is invented. */
export function brandShareLine(rows: BreakdownRow[]): string | null {
  const branded = rows.find((row) => row.key === "BRANDED");
  const total = rows.reduce((sum, row) => sum + row.clicks, 0);
  if (!branded || total <= 0) return null;
  const share = Math.round((branded.clicks / total) * 100);
  return `${share}% of your clicks come from people already searching for your brand.`;
}

/** Whole-number percentage of the total, or null when there is no total. */
export function shareOf(value: number, total: number): number | null {
  return total > 0 ? Math.round((value / total) * 100) : null;
}
