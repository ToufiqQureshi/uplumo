import { DateRangePicker } from "@/client/components/DateRangePicker";
import { cn } from "cn";

type PeriodDays = 7 | 28 | 90;
type Dates = { startDate: string; endDate: string };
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
/** The server refuses a comparison more than this many days longer than the
 *  period (Search Console reads far more rows for a longer base). */
const MAX_EXTRA_DAYS = 3;
const DAY_MS = 86_400_000;

const presets: { key: PeriodKey; label: string }[] = [
  { key: "this-month", label: "This month" },
  { key: "last-month", label: "Last month" },
  { key: 7, label: "7 days" },
  { key: 28, label: "28 days" },
  { key: 90, label: "3 months" },
];

const compareOptions: { mode: ReportCompare["mode"]; label: string }[] = [
  { mode: "previous", label: "Previous period" },
  { mode: "month", label: "Previous month" },
  { mode: "year", label: "Same period last year" },
  { mode: "custom", label: "Custom dates" },
];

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
  return new Date(
    Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() - 3),
  );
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
    return {
      key,
      startDate: dayISO(new Date(Date.UTC(year, month - 1, 1))),
      endDate: dayISO(new Date(Date.UTC(year, month, 0))),
    };
  }
  const dates =
    "startDate" in current ? current : rollingDates(current.key, now);
  return { ...dates, key };
}

function datesOf(period: ReportPeriod, now: Date): Dates {
  return "startDate" in period ? period : rollingDates(period.key, now);
}

/** The compare mode a new period suggests: calendar months compare with the
 *  month before, everything else keeps the choice (month needs a month).
 *  Chosen comparison dates are kept unless the new period overlaps them. */
export function suggestedCompare(
  period: ReportPeriod,
  current: ReportCompare,
  now = new Date(),
): ReportCompare {
  const isMonth = period.key === "this-month" || period.key === "last-month";
  if (current.mode === "custom") {
    if (!compareError(period, current, now)) return current;
    return { mode: isMonth ? "month" : "previous" };
  }
  if (isMonth) return { mode: "month" };
  return current.mode === "month" ? { mode: "previous" } : current;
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
  const { startDate, endDate } = datesOf(period, now);
  const days = (Date.parse(endDate) - Date.parse(startDate)) / DAY_MS + 1;
  const end = new Date(Date.parse(startDate) - DAY_MS);
  return {
    startDate: dayISO(new Date(end.getTime() - (days - 1) * DAY_MS)),
    endDate: dayISO(end),
  };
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
  const days =
    (Date.parse(compare.endDate) - Date.parse(compare.startDate)) / DAY_MS + 1;
  if (days > MAX_DAYS) {
    return `Choose comparison dates of up to ${MAX_DAYS} days.`;
  }
  const { startDate, endDate } = datesOf(period, now);
  if (compare.endDate >= startDate) {
    return "The comparison dates must end before the report period starts.";
  }
  const periodDays = (Date.parse(endDate) - Date.parse(startDate)) / DAY_MS + 1;
  if (days > periodDays + MAX_EXTRA_DAYS) {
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
  const days =
    (Date.parse(period.endDate) - Date.parse(period.startDate)) / 86_400_000 +
    1;
  return days > MAX_DAYS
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

/** Presets plus a two-month calendar for exact dates. */
export function SiteReportPeriod({
  period,
  onChange,
}: {
  period: ReportPeriod;
  onChange: (value: ReportPeriod) => void;
}) {
  const now = new Date();
  const latest = dayISO(latestDate(now));
  const dates = datesOf(period, now);
  const monthReady = thisMonthAvailable(now);
  return (
    <div className="flex flex-wrap items-center gap-2">
      <div
        role="group"
        aria-label="Report period"
        className="inline-flex flex-wrap rounded-lg border border-border bg-muted/40 p-0.5"
      >
        {presets.map(({ key, label }) => {
          const disabled = key === "this-month" && !monthReady;
          return (
            <button
              key={key}
              type="button"
              aria-pressed={period.key === key}
              disabled={disabled}
              title={
                disabled
                  ? "This month has no day with final data yet. Google data is ready three days later."
                  : undefined
              }
              onClick={() => onChange(chooseReportPeriod(key, period, now))}
              className={cn(
                "rounded-md px-2.5 py-1 text-xs font-medium text-muted-foreground hover:text-foreground disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:text-muted-foreground",
                period.key === key && "bg-background text-foreground shadow-sm",
              )}
            >
              {label}
            </button>
          );
        })}
      </div>
      <DateRangePicker
        startDate={dates.startDate}
        endDate={dates.endDate}
        max={latest}
        note="Up to 90 days"
        onApply={(startDate, endDate) =>
          onChange({ key: "custom", startDate, endDate })
        }
      />
    </div>
  );
}

/** Which earlier window the numbers are compared with. */
export function CompareWith({
  value,
  period,
  onChange,
}: {
  value: ReportCompare;
  /** The report period: custom dates start as the month before it. */
  period: ReportPeriod;
  onChange: (value: ReportCompare) => void;
}) {
  const latest = dayISO(latestDate(new Date()));
  return (
    <div className="flex flex-wrap items-center gap-2">
      <div
        role="group"
        aria-label="Compare with"
        className="inline-flex flex-wrap rounded-lg border border-border bg-muted/40 p-0.5"
      >
        {compareOptions.map(({ mode, label }) => (
          <button
            key={mode}
            type="button"
            aria-pressed={value.mode === mode}
            onClick={() => {
              if (value.mode === mode) return;
              onChange(
                mode === "custom"
                  ? { mode, ...defaultCompareDates(period) }
                  : { mode },
              );
            }}
            className={cn(
              "rounded-md px-2.5 py-1 text-xs font-medium text-muted-foreground hover:text-foreground",
              value.mode === mode && "bg-background text-foreground shadow-sm",
            )}
          >
            {label}
          </button>
        ))}
      </div>
      {value.mode === "custom" ? (
        <DateRangePicker
          startDate={value.startDate}
          endDate={value.endDate}
          max={latest}
          note="Up to 90 days, before the report period"
          onApply={(startDate, endDate) =>
            onChange({ mode: "custom", startDate, endDate })
          }
        />
      ) : null}
    </div>
  );
}
