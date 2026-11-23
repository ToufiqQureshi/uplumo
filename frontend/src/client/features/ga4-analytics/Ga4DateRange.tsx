import { DateRangePicker } from "@/client/components/DateRangePicker";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/client/components/ui/select";

type Dates = { startDate: string; endDate: string };

function iso(date: Date): string {
  return date.toISOString().slice(0, 10);
}

/** Preset dates by the viewer's `today` (UTC midnight). Analytics has data
 *  up to yesterday, so every preset ends there at the latest. Null when the
 *  period has no complete day yet (This month on the 1st). */
export function ga4PresetDates(preset: string, today: Date): Dates | null {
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
  { value: "last_7_days", label: "Last 7 days" },
  { value: "last_28_days", label: "Last 28 days" },
  { value: "last_90_days", label: "Last 90 days" },
  { value: "this_month", label: "This month" },
  { value: "last_month", label: "Last month" },
  { value: "last_12_months", label: "Last 12 months" },
];

/** Date picker for the Analytics view. No dates in the URL means the last
 *  28 days, which the server resolves in the property's time zone. */
export function Ga4DateRange({
  value,
  applied,
  onChange,
}: {
  value: Partial<Dates>;
  applied: Dates;
  onChange: (dates: Partial<Dates>) => void;
}) {
  const now = new Date();
  const today = new Date(
    Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate()),
  );
  const items = [
    ...PRESETS.filter((item) => ga4PresetDates(item.value, today) !== null),
    { value: "custom", label: "Custom" },
  ];
  const preset = !value.startDate
    ? "last_28_days"
    : (PRESETS.find((item) => {
        const dates = ga4PresetDates(item.value, today);
        return (
          dates?.startDate === value.startDate &&
          dates?.endDate === value.endDate
        );
      })?.value ?? "custom");
  const maxDate = iso(new Date(today.getTime() - 86_400_000));

  return (
    <div className="flex flex-wrap items-center gap-2">
      <Select
        items={items}
        value={preset}
        onValueChange={(next) => {
          if (next === "last_28_days") {
            onChange({ startDate: undefined, endDate: undefined });
            return;
          }
          const dates = next ? ga4PresetDates(next, today) : null;
          if (dates) onChange(dates);
        }}
      >
        <SelectTrigger size="sm" className="w-40" aria-label="Date range">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {items.map((item) => (
            <SelectItem
              key={item.value}
              value={item.value}
              disabled={item.value === "custom"}
            >
              {item.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <DateRangePicker
        startDate={applied.startDate}
        endDate={applied.endDate}
        max={maxDate}
        note="Up to yesterday"
        onApply={(startDate, endDate) => onChange({ startDate, endDate })}
      />
    </div>
  );
}
