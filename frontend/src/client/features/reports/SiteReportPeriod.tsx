import { DateRangePicker } from "@/client/components/DateRangePicker";
import { cn } from "cn";

type PeriodDays = 7 | 28 | 90;
type Dates = { startDate: string; endDate: string };
export type ReportPeriod =
  | { key: PeriodDays }
  | ({ key: "this-month" | "last-month" | "custom" } & Dates);
type PeriodKey = ReportPeriod["key"];

/** Which earlier window every number is compared with. */
export type ReportCompare = "previous" | "month" | "year";

const presets: { key: PeriodKey; label: string }[] = [
  { key: "this-month", label: "This month" },
  { key: "last-month", label: "Last month" },
  { key: 7, label: "7 days" },
  { key: 28, label: "28 days" },
  { key: 90, label: "3 months" },
];

const compareOptions: { key: ReportCompare; label: string }[] = [
  { key: "previous", label: "Previous period" },
  { key: "month", label: "Previous month" },
  { key: "year", label: "Same period last year" },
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

/** The compare mode a preset suggests: calendar months compare with the
 *  month before, everything else keeps the choice (month needs a month). */
export function suggestedCompare(
  key: PeriodKey,
  current: ReportCompare,
): ReportCompare {
  if (key === "this-month" || key === "last-month") return "month";
  return current === "month" ? "previous" : current;
}

function datesOf(period: ReportPeriod, now: Date): Dates {
  return "startDate" in period ? period : rollingDates(period.key, now);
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
  return days > 90 ? "Choose a date range of up to 90 days." : null;
}

/** Words for the comparison in a title; the server writes the full
 *  sentence with the exact earlier dates. */
const compareWords: Record<ReportCompare, string> = {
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
  return `SEO report · ${reportPeriodLabel(period, now)}${compareWords[compare]}`;
}

/** The report period as the API takes it. */
export function periodInput(period: ReportPeriod) {
  return "startDate" in period
    ? { startDate: period.startDate, endDate: period.endDate }
    : { periodDays: period.key };
}

/** Period and comparison for preview and save. */
export function reportInput(period: ReportPeriod, compare: ReportCompare) {
  return { ...periodInput(period), compare };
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
  onChange,
}: {
  value: ReportCompare;
  onChange: (value: ReportCompare) => void;
}) {
  return (
    <div
      role="group"
      aria-label="Compare with"
      className="inline-flex flex-wrap rounded-lg border border-border bg-muted/40 p-0.5"
    >
      {compareOptions.map(({ key, label }) => (
        <button
          key={key}
          type="button"
          aria-pressed={value === key}
          onClick={() => onChange(key)}
          className={cn(
            "rounded-md px-2.5 py-1 text-xs font-medium text-muted-foreground hover:text-foreground",
            value === key && "bg-background text-foreground shadow-sm",
          )}
        >
          {label}
        </button>
      ))}
    </div>
  );
}
