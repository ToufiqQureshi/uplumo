import {
  addDays,
  dayCount,
  shiftMonths,
  toIsoDay,
  type DateWindow,
} from "@/client/lib/dateWindows";

/** Search Console's own limits, the same ones the Go server enforces
 *  (`backend/internal/gsc/performance.go`: three days of delay, 16 months of
 *  history, and `MaxComparisonExtraDays`). */
const SEARCH_CONSOLE_DELAY_DAYS = 3;
export const SEARCH_CONSOLE_HISTORY_MONTHS = 16;
export const SEARCH_CONSOLE_MAX_EXTRA_DAYS = 3;

const utcToday = (now: Date) =>
  toIsoDay(
    new Date(
      Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate()),
    ),
  );

/** The newest day Search Console has final data for. */
export function latestSearchConsoleDay(now: Date): string {
  return addDays(utcToday(now), -SEARCH_CONSOLE_DELAY_DAYS);
}

/** The oldest day Search Console still keeps. */
export function earliestSearchConsoleDay(now: Date): string {
  return shiftMonths(utcToday(now), -SEARCH_CONSOLE_HISTORY_MONTHS);
}

/** Why a comparison window cannot be used with a period, or null. The
 *  server decides; this only spares a round trip. */
export function searchConsoleCompareError(
  period: DateWindow,
  compare: DateWindow,
  now: Date,
): string | null {
  if (compare.endDate >= period.startDate) {
    return "The comparison dates must end before the period starts.";
  }
  if (compare.startDate < earliestSearchConsoleDay(now)) {
    return `Search Console keeps ${SEARCH_CONSOLE_HISTORY_MONTHS} months of data, so the comparison cannot start that early.`;
  }
  if (dayCount(compare) > dayCount(period) + SEARCH_CONSOLE_MAX_EXTRA_DAYS) {
    return `The comparison can be at most ${SEARCH_CONSOLE_MAX_EXTRA_DAYS} days longer than the period.`;
  }
  return null;
}
