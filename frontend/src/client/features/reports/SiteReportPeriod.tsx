import {
  DateRangeDialog,
  type CompareChoice,
  type CompareOption,
  type DateRangeErrors,
  type DateRangeValue,
  type PeriodChoice,
  type PeriodPreset,
} from "@/client/components/DateRangeDialog";
import {
  dayCount,
  sameDatesLastYear,
  shiftMonths,
  windowBefore,
  type DateWindow,
} from "@/client/lib/dateWindows";
import {
  latestSearchConsoleDay,
  SEARCH_CONSOLE_MAX_EXTRA_DAYS,
} from "@/client/lib/searchConsoleDates";

type PeriodDays = 7 | 28 | 90;
type Dates = DateWindow;
export type ReportPeriod =
  | { key: PeriodDays }
  | ({ key: "this-month" | "last-month" | "custom" } & Dates);
type PeriodKey = ReportPeriod["key"];

/** Which earlier window every number is compared with. Custom dates are
 *  picked on the calendar and may differ in length from the period. */
export type ReportCompare =
  | { mode: "previous" | "month" | "year" }
  | ({ mode: "custom" } & Dates);

const MAX_DAYS = 90;
const MAX_EXTRA_DAYS = SEARCH_CONSOLE_MAX_EXTRA_DAYS;

function formatDay(date: Date, withYear: boolean) {
  return date
    .toLocaleDateString("en-GB", {
      day: "numeric",
      month: "short",
      ...(withYear ? { year: "numeric" } : {}),
      timeZone: "UTC",
    })
    .replace("Sept", "Sep"); // some ICU versions spell it out
}

const dayISO = (date: Date) => date.toISOString().slice(0, 10);
const parseISO = (iso: string) => new Date(`${iso}T00:00:00Z`);

/** The latest day Search Console has final data for: three days ago (UTC). */
function latestDate(now: Date) {
  return parseISO(latestSearchConsoleDay(now));
}

function rollingDates(days: PeriodDays, now: Date): Dates {
  const end = latestDate(now);
  const start = new Date(end);
  start.setUTCDate(end.getUTCDate() - (days - 1));
  return { startDate: dayISO(start), endDate: dayISO(end) };
}

/** "This month" starts on the 1st and ends on the latest available day. */
function thisMonthDates(now: Date): Dates {
  const start = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), 1));
  return { startDate: dayISO(start), endDate: dayISO(latestDate(now)) };
}

/** True when this month has at least one day with final data. */
export function thisMonthAvailable(now = new Date()) {
  const { startDate, endDate } = thisMonthDates(now);
  return startDate <= endDate;
}

export function chooseReportPeriod(
  key: PeriodKey,
  current: ReportPeriod,
  now = new Date(),
): ReportPeriod {
  if (typeof key === "number") return { key };
  if (key === "this-month") return { key, ...thisMonthDates(now) };
  if (key === "last-month") {
    const year = now.getUTCFullYear();
    const month = now.getUTCMonth();
    // Google data lags three days, so a month that ended later than that
    // stops at the latest final day instead of asking for days not ready.
    const monthEnd = dayISO(new Date(Date.UTC(year, month, 0)));
    const latest = dayISO(latestDate(now));
    return {
      key,
      startDate: dayISO(new Date(Date.UTC(year, month - 1, 1))),
      endDate: monthEnd < latest ? monthEnd : latest,
    };
  }
  const dates =
    "startDate" in current ? current : rollingDates(current.key, now);
  return { ...dates, key };
}

function datesOf(period: ReportPeriod, now: Date): Dates {
  return "startDate" in period ? period : rollingDates(period.key, now);
}

/** The calendar month before the period starts: 1 Oct – 31 Oct for a period
 *  that starts on 1 Nov. */
export function monthBefore(period: ReportPeriod, now = new Date()): Dates {
  const start = parseISO(datesOf(period, now).startDate);
  const year = start.getUTCFullYear();
  const month = start.getUTCMonth();
  return {
    startDate: dayISO(new Date(Date.UTC(year, month - 1, 1))),
    endDate: dayISO(new Date(Date.UTC(year, month, 0))),
  };
}

/** Where "Custom dates" starts: the month before the period when it is
 *  allowed, else the same number of days just before the period. */
export function defaultCompareDates(
  period: ReportPeriod,
  now = new Date(),
): Dates {
  const month = monthBefore(period, now);
  if (!compareError(period, { mode: "custom", ...month }, now)) return month;
  return windowBefore(datesOf(period, now));
}

/** Why the chosen comparison dates cannot be used, or null. The server is
 *  the authority; this only spares a round trip. */
export function compareError(
  period: ReportPeriod,
  compare: ReportCompare,
  now = new Date(),
) {
  if (compare.mode !== "custom") return null;
  if (
    !compare.startDate ||
    !compare.endDate ||
    compare.startDate > compare.endDate
  ) {
    return "Enter valid comparison From and To dates in order.";
  }
  const days = dayCount(compare);
  if (days > MAX_DAYS) {
    return `Choose comparison dates of up to ${MAX_DAYS} days.`;
  }
  const { startDate, endDate } = datesOf(period, now);
  if (compare.endDate >= startDate) {
    return "The comparison dates must end before the report period starts.";
  }
  if (days > dayCount({ startDate, endDate }) + MAX_EXTRA_DAYS) {
    return `The comparison dates can be at most ${MAX_EXTRA_DAYS} days longer than the report period.`;
  }
  return null;
}

export function reportPeriodLabel(period: ReportPeriod, now = new Date()) {
  const { startDate, endDate } = datesOf(period, now);
  if (!startDate || !endDate) return "Custom period";
  const start = parseISO(startDate);
  const end = parseISO(endDate);
  return `${formatDay(start, start.getUTCFullYear() !== end.getUTCFullYear())} – ${formatDay(end, true)}`;
}

export function reportPeriodError(period: ReportPeriod, now = new Date()) {
  if (!("startDate" in period)) return null;
  if (
    !period.startDate ||
    !period.endDate ||
    period.startDate > period.endDate
  ) {
    return period.key === "this-month"
      ? "This month has no day with final data yet. Choose another period."
      : "Enter valid From and To dates in order.";
  }
  if (period.endDate > dayISO(latestDate(now))) {
    return `Choose a To date on or before ${formatDay(latestDate(now), true)}.`;
  }
  return dayCount(period) > MAX_DAYS
    ? `Choose a date range of up to ${MAX_DAYS} days.`
    : null;
}

/** Words for the comparison in a title; the server writes the full
 *  sentence with the exact earlier dates. */
const compareWords = {
  previous: "",
  month: " · month on month",
  year: " · year on year",
};

/** The title a report gets until its author writes their own. */
export function defaultReportTitle(
  period: ReportPeriod,
  compare: ReportCompare,
  now = new Date(),
) {
  const words =
    compare.mode === "custom"
      ? ` · vs ${reportPeriodLabel({ key: "custom", ...compare }, now)}`
      : compareWords[compare.mode];
  return `SEO report · ${reportPeriodLabel(period, now)}${words}`;
}

/** The report period as the API takes it. */
export function periodInput(period: ReportPeriod) {
  return "startDate" in period
    ? { startDate: period.startDate, endDate: period.endDate }
    : { periodDays: period.key };
}

/** Period and comparison for preview and save. */
export function reportInput(period: ReportPeriod, compare: ReportCompare) {
  return {
    ...periodInput(period),
    compare: compare.mode,
    ...(compare.mode === "custom"
      ? {
          compareStartDate: compare.startDate,
          compareEndDate: compare.endDate,
        }
      : {}),
  };
}

// The report dialog: the report's own periods and comparisons, shown in the
// shared date range dialog.

const ROLLING: PeriodDays[] = [7, 28, 90];
const NAMED = {
  "this-month": { label: "This month", words: "this month" },
  "last-month": { label: "Last month", words: "last month" },
} as const;

function periodWords(key: string) {
  if (key === "this-month" || key === "last-month") return NAMED[key].words;
  return ROLLING.some((days) => String(days) === key)
    ? `last ${key} days`
    : "this period";
}

function reportPresets(now: Date): PeriodPreset[] {
  const monthReady = thisMonthAvailable(now);
  const month = (key: "this-month" | "last-month"): PeriodPreset => ({
    key,
    label: NAMED[key].label,
    dates: datesOf(chooseReportPeriod(key, { key: 28 }, now), now),
    ...(key === "this-month" && !monthReady
      ? {
          disabledReason:
            "This month has no day with final data yet. Google data is ready three days later.",
        }
      : {}),
  });
  return [
    month("this-month"),
    month("last-month"),
    ...ROLLING.map((days) => ({
      key: String(days),
      label: `Last ${days} days`,
      dates: rollingDates(days, now),
    })),
  ];
}

/** The calendar months before the period, or the same dates a month earlier
 *  when the period is not whole months: the window the server compares with. */
function monthWindowBefore(period: Dates): Dates {
  const { startDate, endDate } = period;
  const wholeMonths = wholeMonthCount(period);
  return wholeMonths > 0
    ? {
        startDate: shiftMonths(startDate, -wholeMonths),
        endDate: windowBefore(period).endDate,
      }
    : {
        startDate: shiftMonths(startDate, -1),
        endDate: shiftMonths(endDate, -1),
      };
}

/** How many whole calendar months the window spans, or 0. */
function wholeMonthCount({ startDate, endDate }: Dates) {
  const start = parseISO(startDate);
  const end = parseISO(endDate);
  const nextDay = new Date(end.getTime() + 86_400_000);
  if (start.getUTCDate() !== 1 || nextDay.getUTCDate() !== 1) return 0;
  return (
    end.getUTCFullYear() * 12 +
    end.getUTCMonth() -
    (start.getUTCFullYear() * 12 + start.getUTCMonth()) +
    1
  );
}

function reportCompareOptions(
  period: PeriodChoice,
  now: Date,
): CompareOption[] {
  const words = periodWords(period.key);
  const month = monthWindowBefore(period);
  const monthPeriod =
    period.key === "this-month" || period.key === "last-month";
  return [
    {
      mode: "previous",
      label: `Compare ${words} to previous period`,
      dates: windowBefore(period),
    },
    {
      mode: "month",
      label: `Compare ${words} with the previous month`,
      dates: month,
      preferred: monthPeriod,
      ...(month.endDate >= period.startDate
        ? {
            disabledReason:
              "This range is longer than a month, so it cannot be compared with the month before.",
          }
        : {}),
    },
    {
      mode: "year",
      label: `Compare ${words} year over year`,
      dates: sameDatesLastYear(period),
    },
    {
      mode: "custom",
      label: "Custom",
      custom: true,
      dates: defaultCompareDates(periodFromChoice(period), now),
    },
  ];
}

function periodFromChoice(choice: PeriodChoice): ReportPeriod {
  const rolling = ROLLING.find((days) => String(days) === choice.key);
  if (rolling) return { key: rolling };
  const { startDate, endDate } = choice;
  return {
    key:
      choice.key === "this-month" || choice.key === "last-month"
        ? choice.key
        : "custom",
    startDate,
    endDate,
  };
}

function compareFromChoice(choice: CompareChoice): ReportCompare {
  const { mode, startDate, endDate } = choice;
  return mode === "custom"
    ? { mode, startDate, endDate }
    : { mode: mode === "month" || mode === "year" ? mode : "previous" };
}

function choiceFrom(
  period: ReportPeriod,
  compare: ReportCompare,
  now: Date,
): DateRangeValue {
  const dates = datesOf(period, now);
  const choice: PeriodChoice = { key: String(period.key), ...dates };
  const earlier =
    compare.mode === "custom"
      ? compare
      : (reportCompareOptions(choice, now).find(
          (option) => option.mode === compare.mode,
        )?.dates ?? windowBefore(dates));
  return {
    period: choice,
    compare: {
      mode: compare.mode,
      startDate: earlier.startDate,
      endDate: earlier.endDate,
    },
  };
}

function validateChoice(value: DateRangeValue, now: Date): DateRangeErrors {
  const period = periodFromChoice(value.period);
  return {
    period: reportPeriodError(period, now),
    compare: compareError(period, compareFromChoice(value.compare), now),
  };
}

/** The report toolbar's one date control: the period and what it is compared
 *  with, in a dialog. The preview reads again only after Apply. */
export function ReportDateRange({
  period,
  compare,
  onApply,
}: {
  period: ReportPeriod;
  compare: ReportCompare;
  onApply: (period: ReportPeriod, compare: ReportCompare) => void;
}) {
  const now = new Date();
  const latest = dayISO(latestDate(now));
  return (
    <DateRangeDialog
      value={choiceFrom(period, compare, now)}
      presets={reportPresets(now)}
      compareOptions={(choice) => reportCompareOptions(choice, now)}
      periodBounds={{ max: latest }}
      validate={(value) => validateChoice(value, now)}
      onApply={(value) =>
        onApply(
          periodFromChoice(value.period),
          compareFromChoice(value.compare),
        )
      }
    />
  );
}

/** The period and comparison a saved report was built with, back in the
 *  builder's shape. Exact dates come back as a custom period, so a report
 *  opened later keeps the dates it was sent with. */
export function savedPeriod(saved: {
  periodDays: number;
  startDate?: string;
  endDate?: string;
  compare?: "previous" | "month" | "year" | "custom";
  compareStartDate?: string;
  compareEndDate?: string;
}): { period: ReportPeriod; compare: ReportCompare } {
  const period: ReportPeriod =
    saved.startDate && saved.endDate
      ? { key: "custom", startDate: saved.startDate, endDate: saved.endDate }
      : { key: isPeriodDays(saved.periodDays) ? saved.periodDays : 28 };
  const mode = saved.compare ?? "previous";
  const compare: ReportCompare =
    mode === "custom"
      ? {
          mode,
          startDate: saved.compareStartDate ?? "",
          endDate: saved.compareEndDate ?? "",
        }
      : { mode };
  return { period, compare };
}

function isPeriodDays(days: number): days is PeriodDays {
  return days === 7 || days === 28 || days === 90;
}
