/** Calendar-day helpers for date ranges. Dates are ISO `YYYY-MM-DD` strings
 *  compared as plain calendar days (UTC), never as moments in time. */
export type DateWindow = { startDate: string; endDate: string };

const DAY_MS = 86_400_000;
const ISO_DAY = /^\d{4}-\d{2}-\d{2}$/;

export const toIsoDay = (date: Date) => date.toISOString().slice(0, 10);
const parseIsoDay = (iso: string) => new Date(`${iso}T00:00:00Z`);

/** True for a real calendar day such as 2026-02-28, false for 2026-02-30. */
function isIsoDay(value: string): boolean {
  if (!ISO_DAY.test(value)) return false;
  const date = parseIsoDay(value);
  return Number.isFinite(date.getTime()) && toIsoDay(date) === value;
}

/** True for two real days in order. */
export function isWindow(window: DateWindow): boolean {
  return (
    isIsoDay(window.startDate) &&
    isIsoDay(window.endDate) &&
    window.startDate <= window.endDate
  );
}

export function addDays(iso: string, days: number): string {
  return toIsoDay(new Date(parseIsoDay(iso).getTime() + days * DAY_MS));
}

/** Days from `from` to `to` (negative when `to` is earlier). */
export function daysBetween(from: string, to: string): number {
  return Math.round(
    (parseIsoDay(to).getTime() - parseIsoDay(from).getTime()) / DAY_MS,
  );
}

/** Both ends counted: 1 Nov to 28 Nov is 28 days. */
export function dayCount(window: DateWindow): number {
  return daysBetween(window.startDate, window.endDate) + 1;
}

/** Moves a day by whole months and keeps it inside the target month:
 *  31 Mar minus one month is 28 (or 29) Feb, not 3 Mar. */
export function shiftMonths(iso: string, months: number): string {
  const day = parseIsoDay(iso);
  const first = new Date(
    Date.UTC(day.getUTCFullYear(), day.getUTCMonth() + months, 1),
  );
  const lastDay = new Date(
    Date.UTC(first.getUTCFullYear(), first.getUTCMonth() + 1, 0),
  ).getUTCDate();
  return toIsoDay(
    new Date(
      Date.UTC(
        first.getUTCFullYear(),
        first.getUTCMonth(),
        Math.min(day.getUTCDate(), lastDay),
      ),
    ),
  );
}

/** The same dates a year earlier. */
export function sameDatesLastYear(window: DateWindow): DateWindow {
  return {
    startDate: shiftMonths(window.startDate, -12),
    endDate: shiftMonths(window.endDate, -12),
  };
}

/** The window of the same length that ends the day before this one starts. */
export function windowBefore(window: DateWindow): DateWindow {
  const days = dayCount(window);
  const endDate = addDays(window.startDate, -1);
  return { startDate: addDays(endDate, -(days - 1)), endDate };
}

function shortDay(iso: string, withYear: boolean): string {
  return parseIsoDay(iso).toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    ...(withYear ? { year: "numeric" } : {}),
    timeZone: "UTC",
  });
}

/** "26 Oct – 22 Nov 2026", with the first year only when it differs. */
export function formatDateRange(window: DateWindow): string {
  const sameYear = window.startDate.slice(0, 4) === window.endDate.slice(0, 4);
  return `${shortDay(window.startDate, !sameYear)} – ${shortDay(window.endDate, true)}`;
}
