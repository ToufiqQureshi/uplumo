import {
  DateRangeDialog,
  type CompareOption,
  type DateRangeErrors,
  type DateRangeValue,
  type PeriodChoice,
  type PeriodPreset,
} from "@/client/components/DateRangeDialog";
import {
  addDays,
  isWindow,
  sameDatesLastYear,
  toIsoDay,
  windowBefore,
  type DateWindow,
} from "@/client/lib/dateWindows";
import type { SearchPerformanceSearch } from "@/types/schemas/search-performance";
import type { Ga4Dates } from "./ga4Api";

function iso(date: Date): string {
  return toIsoDay(date);
}

/** Preset dates by the viewer's `today` (UTC midnight). Analytics has data
 *  up to yesterday, so every preset ends there at the latest. Null when the
 *  period has no complete day yet (This month on the 1st). */
export function ga4PresetDates(preset: string, today: Date): DateWindow | null {
  const yesterday = new Date(today);
  yesterday.setUTCDate(yesterday.getUTCDate() - 1);
  const daysBack = (days: number) => {
    const start = new Date(yesterday);
    start.setUTCDate(start.getUTCDate() - (days - 1));
    return { startDate: iso(start), endDate: iso(yesterday) };
  };
  const year = today.getUTCFullYear();
  const month = today.getUTCMonth();
  switch (preset) {
    case "last_7_days":
      return daysBack(7);
    case "last_28_days":
      return daysBack(28);
    case "last_90_days":
      return daysBack(90);
    case "last_12_months":
      return daysBack(365);
    case "this_month": {
      const start = new Date(Date.UTC(year, month, 1));
      return start > yesterday
        ? null
        : { startDate: iso(start), endDate: iso(yesterday) };
    }
    case "last_month":
      return {
        startDate: iso(new Date(Date.UTC(year, month - 1, 1))),
        endDate: iso(new Date(Date.UTC(year, month, 0))),
      };
    default:
      return null;
  }
}

const PRESETS = [
  { value: "last_7_days", label: "Last 7 days", words: "last 7 days" },
  { value: "last_28_days", label: "Last 28 days", words: "last 28 days" },
  { value: "last_90_days", label: "Last 90 days", words: "last 90 days" },
  { value: "this_month", label: "This month", words: "this month" },
  { value: "last_month", label: "Last month", words: "last month" },
  { value: "last_12_months", label: "Last 12 months", words: "last year" },
];

const DEFAULT_PRESET = "last_28_days";

const utcToday = (now: Date) =>
  new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate()));

function presets(now: Date): PeriodPreset[] {
  const today = utcToday(now);
  return PRESETS.flatMap(({ value, label }) => {
    const dates = ga4PresetDates(value, today);
    return dates ? [{ key: value, label, dates }] : [];
  });
}

/** Analytics has data up to yesterday. The server counts yesterday in the
 *  property's time zone, which can be a day ahead of UTC: the end of the
 *  window it resolved (`applied`) is never later than that day, so when it
 *  is later than UTC's yesterday it is the newest day offered. */
function latestDay(now: Date, applied: DateWindow): string {
  const utcYesterday = addDays(toIsoDay(utcToday(now)), -1);
  return applied.endDate > utcYesterday ? applied.endDate : utcYesterday;
}

function compareOptions(period: PeriodChoice): CompareOption[] {
  const words =
    PRESETS.find((item) => item.value === period.key)?.words ?? "this period";
  const before = windowBefore(period);
  return [
    {
      mode: "previous",
      label: `Compare ${words} to previous period`,
      dates: before,
    },
    {
      mode: "year",
      label: `Compare ${words} year over year`,
      dates: sameDatesLastYear(period),
    },
    { mode: "custom", label: "Custom", custom: true, dates: before },
  ];
}

/** What stops a period or comparison from being applied. The server is the
 *  authority; this only spares a round trip. */
export function ga4ValidateRange(
  value: DateRangeValue,
  applied: DateWindow,
  now: Date,
): DateRangeErrors {
  const latest = latestDay(now, applied);
  const { period, compare } = value;
  return {
    period:
      isWindow(period) && period.endDate > latest
        ? `Choose an end date on or before ${latest}: Analytics has data up to yesterday.`
        : null,
    compare:
      compare.mode === "custom" &&
      isWindow(period) &&
      isWindow(compare) &&
      compare.endDate >= period.startDate
        ? "The comparison dates must end before the period starts."
        : null,
  };
}

/** The dialog's value for what the URL says. `applied` is the window the
 *  server resolved, used when the URL holds no dates (the last 28 days in
 *  the property's time zone). */
export function ga4ValueFrom(
  dates: Ga4Dates,
  applied: DateWindow,
  now: Date,
): DateRangeValue {
  const today = utcToday(now);
  const window: DateWindow =
    dates.startDate && dates.endDate
      ? { startDate: dates.startDate, endDate: dates.endDate }
      : applied;
  const preset = dates.startDate
    ? PRESETS.find((item) => {
        const preview = ga4PresetDates(item.value, today);
        return (
          preview?.startDate === window.startDate &&
          preview.endDate === window.endDate
        );
      })?.value
    : DEFAULT_PRESET;
  const period: PeriodChoice = { key: preset ?? "custom", ...window };
  if (dates.compareStartDate && dates.compareEndDate) {
    const earlier = {
      startDate: dates.compareStartDate,
      endDate: dates.compareEndDate,
    };
    const year = sameDatesLastYear(window);
    const isYear =
      earlier.startDate === year.startDate && earlier.endDate === year.endDate;
    return {
      period,
      compare: { mode: isYear ? "year" : "custom", ...earlier },
    };
  }
  return {
    period,
    compare: { mode: "previous", ...windowBefore(window) },
  };
}

/** The URL's dates for a dialog value. The default (last 28 days against the
 *  28 before) writes none; everything else writes exact days, so the period
 *  and its comparison line up whatever the property's time zone. */
export function ga4DatesFrom(value: DateRangeValue): Ga4Dates {
  const { period, compare } = value;
  if (period.key === DEFAULT_PRESET && compare.mode === "previous") return {};
  return {
    startDate: period.startDate,
    endDate: period.endDate,
    ...(compare.mode === "previous"
      ? {}
      : {
          compareStartDate: compare.startDate,
          compareEndDate: compare.endDate,
        }),
  };
}

/** The Analytics view's dates in the URL. */
export function ga4DatesFromSearch(search: SearchPerformanceSearch): Ga4Dates {
  return {
    ...(search.gaStart && search.gaEnd
      ? { startDate: search.gaStart, endDate: search.gaEnd }
      : {}),
    ...(search.gaCompareStart && search.gaCompareEnd
      ? {
          compareStartDate: search.gaCompareStart,
          compareEndDate: search.gaCompareEnd,
        }
      : {}),
  };
}

export function ga4SearchFromDates(
  dates: Ga4Dates,
): Partial<SearchPerformanceSearch> {
  return {
    gaStart: dates.startDate,
    gaEnd: dates.endDate,
    gaCompareStart: dates.compareStartDate,
    gaCompareEnd: dates.compareEndDate,
  };
}

/** The Analytics view's date control: the period and what it is compared
 *  with, in a dialog. The page reads again only after Apply. */
export function Ga4DateRange({
  value,
  applied,
  onChange,
}: {
  value: Ga4Dates;
  applied: DateWindow;
  onChange: (dates: Ga4Dates) => void;
}) {
  const now = new Date();
  return (
    <DateRangeDialog
      value={ga4ValueFrom(value, applied, now)}
      presets={presets(now)}
      compareOptions={compareOptions}
      periodBounds={{ max: latestDay(now, applied) }}
      validate={(next) => ga4ValidateRange(next, applied, now)}
      onApply={(next) => onChange(ga4DatesFrom(next))}
    />
  );
}
