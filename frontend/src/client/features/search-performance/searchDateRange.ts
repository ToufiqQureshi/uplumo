import type {
  CompareOption,
  DateRangeErrors,
  DateRangeValue,
  PeriodChoice,
  PeriodPreset,
} from "@/client/components/DateRangeDialog";
import {
  addDays,
  isWindow,
  sameDatesLastYear,
  shiftMonths,
  toIsoDay,
  windowBefore,
  type DateWindow,
} from "@/client/lib/dateWindows";
import {
  earliestSearchConsoleDay,
  latestSearchConsoleDay,
  SEARCH_CONSOLE_HISTORY_MONTHS,
  searchConsoleCompareError,
} from "@/client/lib/searchConsoleDates";
import type {
  SEARCH_PERFORMANCE_RANGES,
  SearchPerformanceSearch,
} from "@/types/schemas/search-performance";

type Range = (typeof SEARCH_PERFORMANCE_RANGES)[number];

/** Rolling ranges Search Console resolves itself (`range` in the URL). */
const ROLLING_PRESETS = [
  { value: "last_7_days", label: "Last 7 days", words: "last 7 days" },
  { value: "last_28_days", label: "Last 28 days", words: "last 28 days" },
  { value: "last_3_months", label: "Last 3 months", words: "last 3 months" },
  { value: "last_6_months", label: "Last 6 months", words: "last 6 months" },
  {
    value: "last_12_months",
    label: "Last 12 months",
    words: "last 12 months",
  },
  {
    value: "last_16_months",
    label: "Last 16 months",
    words: "last 16 months",
  },
] as const satisfies readonly {
  value: Range;
  label: string;
  words: string;
}[];

const MONTH_PRESETS = [
  { value: "this_month", label: "This month", words: "this month" },
  { value: "last_month", label: "Last month", words: "last month" },
] as const;
type MonthPreset = (typeof MONTH_PRESETS)[number]["value"];

const DEFAULT_RANGE: Range = "last_28_days";

/** The days a rolling range covers: the same window the Go server resolves
 *  (`resolveDateRange` in `backend/internal/gsc/performance.go`), ending at
 *  the newest day Search Console has final data for. */
function rollingWindow(range: Range, now: Date): DateWindow {
  const endDate = latestSearchConsoleDay(now);
  const floor = earliestSearchConsoleDay(now);
  const start = (() => {
    switch (range) {
      case "last_7_days":
        return addDays(endDate, -6);
      case "last_28_days":
        return addDays(endDate, -27);
      case "last_3_months":
        return addDays(shiftMonths(endDate, -3), 1);
      case "last_6_months":
        return addDays(shiftMonths(endDate, -6), 1);
      case "last_12_months":
        return addDays(shiftMonths(endDate, -12), 1);
      case "last_16_months":
        return addDays(shiftMonths(endDate, -16), 1);
    }
  })();
  return { startDate: start < floor ? floor : start, endDate };
}

/** Calendar-month dates for a month preset, by the viewer's `today` (UTC).
 *  `latest` is the newest day Search Console has data for (it lags a few
 *  days), so a range never ends after it. Null when the month has no data
 *  day yet, such as "This month" on the 1st to 3rd. */
export function monthPresetDates(
  preset: MonthPreset,
  today: Date,
  latest: Date,
): DateWindow | null {
  const offset = preset === "this_month" ? 0 : 1;
  const year = today.getUTCFullYear();
  const month = today.getUTCMonth() - offset;
  const start = new Date(Date.UTC(year, month, 1));
  const monthEnd = new Date(Date.UTC(year, month + 1, 0));
  const end = monthEnd < latest ? monthEnd : latest;
  if (end < start) return null;
  return { startDate: toIsoDay(start), endDate: toIsoDay(end) };
}

const utcDay = (now: Date) =>
  new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate()));

function monthWindow(preset: MonthPreset, now: Date): DateWindow | null {
  return monthPresetDates(
    preset,
    utcDay(now),
    new Date(`${latestSearchConsoleDay(now)}T00:00:00Z`),
  );
}

export function searchPresets(now: Date): PeriodPreset[] {
  return [
    ...ROLLING_PRESETS.map(({ value, label }) => ({
      key: value,
      label,
      dates: rollingWindow(value, now),
    })),
    ...MONTH_PRESETS.flatMap(({ value, label }) => {
      const dates = monthWindow(value, now);
      return dates ? [{ key: value, label, dates }] : [];
    }),
  ];
}

function wordsFor(key: string): string {
  return (
    [...ROLLING_PRESETS, ...MONTH_PRESETS].find((item) => item.value === key)
      ?.words ?? "this period"
  );
}

/** The period the URL asks for, with its days. A preset keeps its key; any
 *  other dates are "custom". */
function periodFromSearch(
  search: SearchPerformanceSearch,
  now: Date,
): PeriodChoice {
  const { startDate, endDate } = search;
  if (startDate && endDate) {
    const month = MONTH_PRESETS.find((item) => {
      const dates = monthWindow(item.value, now);
      return dates?.startDate === startDate && dates.endDate === endDate;
    });
    return { key: month?.value ?? "custom", startDate, endDate };
  }
  const range = search.range ?? DEFAULT_RANGE;
  return { key: range, ...rollingWindow(range, now) };
}

type Compare = { mode: "previous" | "year" | "custom" } & DateWindow;

/** The earlier window the URL asks for. A custom one without both dates is
 *  the previous period, which is also what the server does with no dates. */
function compareFromSearch(
  search: SearchPerformanceSearch,
  period: DateWindow,
): Compare {
  if (search.compare === "custom" && search.compareStart && search.compareEnd) {
    return {
      mode: "custom",
      startDate: search.compareStart,
      endDate: search.compareEnd,
    };
  }
  if (search.compare === "year") {
    return { mode: "year", ...sameDatesLastYear(period) };
  }
  return { mode: "previous", ...windowBefore(period) };
}

/** The dialog's value for what the URL says. */
export function valueFromSearch(
  search: SearchPerformanceSearch,
  now: Date,
): DateRangeValue {
  const period = periodFromSearch(search, now);
  return { period, compare: compareFromSearch(search, period) };
}

/** The comparison dates to send with the API call: only for a comparison the
 *  server cannot work out itself. "Previous period" sends none. */
export function compareDatesFromSearch(
  search: SearchPerformanceSearch,
  now: Date,
): { compareStartDate: string; compareEndDate: string } | null {
  const compare = compareFromSearch(search, periodFromSearch(search, now));
  return compare.mode === "previous"
    ? null
    : { compareStartDate: compare.startDate, compareEndDate: compare.endDate };
}

/** The URL update for a dialog value. A rolling preset stays rolling. */
export function searchFromValue(
  value: DateRangeValue,
): Partial<SearchPerformanceSearch> {
  const { period, compare } = value;
  const rolling = ROLLING_PRESETS.find((item) => item.value === period.key);
  return {
    page: undefined,
    range: rolling?.value,
    startDate: rolling ? undefined : period.startDate,
    endDate: rolling ? undefined : period.endDate,
    compare:
      compare.mode === "year" || compare.mode === "custom"
        ? compare.mode
        : undefined,
    compareStart: compare.mode === "custom" ? compare.startDate : undefined,
    compareEnd: compare.mode === "custom" ? compare.endDate : undefined,
  };
}

export function searchCompareOptions(
  period: PeriodChoice,
  now: Date,
): CompareOption[] {
  const words = wordsFor(period.key);
  const earliest = earliestSearchConsoleDay(now);
  const before = windowBefore(period);
  const lastYear = sameDatesLastYear(period);
  return [
    {
      mode: "previous",
      label: `Compare ${words} to previous period`,
      dates: before,
      ...(before.startDate < earliest
        ? {
            note: `Google only keeps the last ${SEARCH_CONSOLE_HISTORY_MONTHS} months. This full comparison goes back too far.`,
          }
        : {}),
    },
    {
      mode: "year",
      label: `Compare ${words} year over year`,
      dates: lastYear,
      ...(lastYear.startDate < earliest
        ? {
            disabledReason: `Search Console keeps ${SEARCH_CONSOLE_HISTORY_MONTHS} months, so last year's dates are no longer available.`,
          }
        : {}),
    },
    {
      mode: "custom",
      label: "Choose comparison dates",
      custom: true,
      dates: {
        ...before,
        startDate: before.startDate < earliest ? earliest : before.startDate,
      },
      ...(before.endDate < earliest
        ? {
            disabledReason:
              "Choose a more recent report start date to compare with earlier dates.",
          }
        : {}),
    },
  ];
}

/** What stops a period or comparison from being applied. The server is the
 *  authority; this only spares a round trip. */
export function validateSearchRange(
  value: DateRangeValue,
  now: Date,
): DateRangeErrors {
  const { period, compare } = value;
  const errors: DateRangeErrors = {};
  if (isWindow(period)) {
    if (period.endDate > latestSearchConsoleDay(now)) {
      errors.period = `Choose an end date on or before ${latestSearchConsoleDay(now)}: Search Console data is ready three days later.`;
    } else if (period.endDate < earliestSearchConsoleDay(now)) {
      errors.period = `Search Console keeps ${SEARCH_CONSOLE_HISTORY_MONTHS} months of data. Choose a later end date.`;
    }
  }
  if (compare.mode === "custom" && isWindow(period) && isWindow(compare)) {
    errors.compare = searchConsoleCompareError(period, compare, now);
  }
  return errors;
}
