import { useState } from "react";
import { Popover } from "@base-ui/react/popover";
import { CalendarDays, ChevronLeft, ChevronRight } from "lucide-react";
import { cn } from "cn";
import { Button } from "@/client/components/ui/button";

type Draft = { start?: string; end?: string };
type Month = { year: number; month: number };

const pad = (value: number) => String(value).padStart(2, "0");
const isoDay = (year: number, month: number, day: number) =>
  `${year}-${pad(month + 1)}-${pad(day)}`;
const monthOf = (iso: string): Month => ({
  year: Number(iso.slice(0, 4)),
  month: Number(iso.slice(5, 7)) - 1,
});
const shift = ({ year, month }: Month, by: number): Month => {
  const date = new Date(Date.UTC(year, month + by, 1));
  return { year: date.getUTCFullYear(), month: date.getUTCMonth() };
};
const monthKey = ({ year, month }: Month) => year * 12 + month;
const utc = (iso: string) => new Date(`${iso}T00:00:00Z`);

/** One month as ISO days, led by blanks so every week starts on Monday. */
export function monthCells(year: number, month: number): (string | null)[] {
  const lead = (new Date(Date.UTC(year, month, 1)).getUTCDay() + 6) % 7;
  const days = new Date(Date.UTC(year, month + 1, 0)).getUTCDate();
  return [
    ...Array.from({ length: lead }, () => null),
    ...Array.from({ length: days }, (_, i) => isoDay(year, month, i + 1)),
  ];
}

/** The first click starts a range, the second ends it (either order). */
export function pickDay(draft: Draft, day: string): Draft {
  if (!draft.start || draft.end) return { start: day };
  return day < draft.start
    ? { start: day, end: draft.start }
    : { start: draft.start, end: day };
}

/** "26 Oct – 22 Nov 2026", with the first year only when it differs. */
export function formatRange(start: string, end: string): string {
  const sameYear = start.slice(0, 4) === end.slice(0, 4);
  const short = (iso: string, withYear: boolean) =>
    utc(iso).toLocaleDateString(undefined, {
      day: "numeric",
      month: "short",
      ...(withYear ? { year: "numeric" } : {}),
      timeZone: "UTC",
    });
  return `${short(start, !sameYear)} – ${short(end, true)}`;
}

// 1 Jan 2024 was a Monday.
const WEEKDAYS = Array.from({ length: 7 }, (_, i) =>
  new Date(Date.UTC(2024, 0, 1 + i)).toLocaleDateString(undefined, {
    weekday: "narrow",
    timeZone: "UTC",
  }),
);

function MonthGrid({
  view,
  draft,
  hover,
  min,
  max,
  onPick,
  onHover,
}: {
  view: Month;
  draft: Draft;
  hover?: string;
  min?: string;
  max: string;
  onPick: (day: string) => void;
  onHover: (day?: string) => void;
}) {
  const end = draft.end ?? (draft.start && hover ? hover : undefined);
  const [from, to] =
    draft.start && end
      ? draft.start <= end
        ? [draft.start, end]
        : [end, draft.start]
      : [draft.start, draft.start];
  return (
    <div className="w-64">
      <p className="mb-2 text-center text-sm font-medium">
        {new Date(Date.UTC(view.year, view.month, 1)).toLocaleDateString(
          undefined,
          { month: "long", year: "numeric", timeZone: "UTC" },
        )}
      </p>
      <div className="grid grid-cols-7 text-center text-xs text-muted-foreground">
        {WEEKDAYS.map((day, i) => (
          <span key={i} className="py-1">
            {day}
          </span>
        ))}
      </div>
      <div className="grid grid-cols-7" onMouseLeave={() => onHover()}>
        {monthCells(view.year, view.month).map((day, i) => {
          if (!day) return <span key={`blank-${i}`} />;
          const disabled = day > max || (min !== undefined && day < min);
          const edge = day === from || day === to;
          const inside = from && to && day > from && day < to;
          return (
            <button
              key={day}
              type="button"
              disabled={disabled}
              aria-pressed={edge}
              aria-label={utc(day).toLocaleDateString(undefined, {
                dateStyle: "long",
                timeZone: "UTC",
              })}
              onClick={() => onPick(day)}
              onMouseEnter={() => onHover(day)}
              className={cn(
                "h-8 text-sm tabular-nums transition-colors",
                "disabled:cursor-not-allowed disabled:text-muted-foreground/40",
                !disabled && !edge && "rounded-md hover:bg-muted",
                inside && "rounded-none bg-primary/15",
                edge &&
                  "rounded-md bg-primary font-medium text-primary-foreground",
              )}
            >
              {Number(day.slice(8))}
            </button>
          );
        })}
      </div>
    </div>
  );
}

/**
 * A button showing the chosen period that opens a two-month calendar.
 * Pick a start and an end day, then Apply; nothing changes until Apply.
 * Dates are ISO `YYYY-MM-DD` strings, compared as plain calendar days.
 */
export function DateRangePicker({
  startDate,
  endDate,
  min,
  max,
  note,
  onApply,
}: {
  startDate: string;
  endDate: string;
  min?: string;
  max: string;
  /** A line under the calendar, such as how far back data goes. */
  note?: string;
  onApply: (startDate: string, endDate: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState<Draft>({});
  const [hover, setHover] = useState<string>();
  const [left, setLeft] = useState<Month>(() => shift(monthOf(endDate), -1));
  const right = shift(left, 1);
  const canApply =
    draft.start !== undefined &&
    draft.end !== undefined &&
    (draft.start !== startDate || draft.end !== endDate);

  return (
    <Popover.Root
      open={open}
      onOpenChange={(next) => {
        if (next) {
          setDraft({ start: startDate, end: endDate });
          setLeft(shift(monthOf(endDate), -1));
        }
        setOpen(next);
      }}
    >
      <Popover.Trigger
        render={
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-8 gap-2 font-normal tabular-nums"
            aria-label="Choose dates"
          />
        }
      >
        <CalendarDays className="size-4 text-muted-foreground" />
        {formatRange(startDate, endDate)}
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner
          side="bottom"
          align="start"
          sideOffset={6}
          className="isolate z-50"
        >
          <Popover.Popup className="space-y-3 rounded-lg bg-popover p-3 text-popover-foreground shadow-lg ring-1 ring-foreground/10 outline-none">
            <div className="flex items-start gap-4">
              <Button
                type="button"
                size="icon-sm"
                variant="ghost"
                aria-label="Previous month"
                disabled={
                  min !== undefined && monthKey(left) <= monthKey(monthOf(min))
                }
                onClick={() => setLeft(shift(left, -1))}
              >
                <ChevronLeft />
              </Button>
              <MonthGrid
                view={left}
                draft={draft}
                hover={hover}
                min={min}
                max={max}
                onPick={(day) => setDraft(pickDay(draft, day))}
                onHover={setHover}
              />
              <div className="hidden sm:block">
                <MonthGrid
                  view={right}
                  draft={draft}
                  hover={hover}
                  min={min}
                  max={max}
                  onPick={(day) => setDraft(pickDay(draft, day))}
                  onHover={setHover}
                />
              </div>
              <Button
                type="button"
                size="icon-sm"
                variant="ghost"
                aria-label="Next month"
                disabled={monthKey(right) >= monthKey(monthOf(max))}
                onClick={() => setLeft(shift(left, 1))}
              >
                <ChevronRight />
              </Button>
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-3">
              <p className="text-xs text-muted-foreground">
                {draft.start && draft.end
                  ? formatRange(draft.start, draft.end)
                  : "Pick the last day"}
                {note ? ` · ${note}` : ""}
              </p>
              <div className="flex gap-2">
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => setOpen(false)}
                >
                  Cancel
                </Button>
                <Button
                  type="button"
                  size="sm"
                  disabled={!canApply}
                  onClick={() => {
                    if (!draft.start || !draft.end) return;
                    onApply(draft.start, draft.end);
                    setOpen(false);
                  }}
                >
                  Apply
                </Button>
              </div>
            </div>
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  );
}
