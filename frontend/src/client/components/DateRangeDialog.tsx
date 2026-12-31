import { useRef, useState, type ReactNode } from "react";
import { CalendarDays } from "lucide-react";
import { cn } from "cn";
import { DayPicker, TZDate } from "react-day-picker";
import { Button } from "@/client/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/client/components/ui/dialog";
import { Input } from "@/client/components/ui/input";
import { RadioGroup, RadioGroupItem } from "@/client/components/ui/radio-group";
import { Tabs, TabsList, TabsTrigger } from "@/client/components/ui/tabs";
import {
  addDays,
  formatDateRange,
  isWindow,
  toIsoDay,
  type DateWindow,
} from "@/client/lib/dateWindows";

/** The period being looked at. `key` names a preset, or is "custom". */
export type PeriodChoice = DateWindow & { key: string };
/** The earlier window it is compared with. `mode` names an option. */
export type CompareChoice = DateWindow & { mode: string };
export type DateRangeValue = { period: PeriodChoice; compare: CompareChoice };

export type PeriodPreset = {
  key: string;
  label: string;
  /** The days the preset covers, shown beside its name. */
  dates: DateWindow;
  /** Why the preset cannot be chosen now; it is then shown greyed out. */
  disabledReason?: string;
};

export type CompareOption = {
  mode: string;
  /** The whole sentence, such as "Compare last 28 days to previous period". */
  label: string;
  /** The earlier window this option means for the chosen period. For the
   *  custom option it is only where the dates start. */
  dates: DateWindow;
  /** The option whose dates the person types. */
  custom?: boolean;
  /** Chosen when the period changes, unless a custom window still works. */
  preferred?: boolean;
  disabledReason?: string;
  /** A line under the option that does not stop it being chosen. */
  note?: string;
};

export type DateRangeErrors = {
  period?: string | null;
  compare?: string | null;
};

type Bounds = { min?: string; max?: string };

/** One dialog for the period and what it is compared with, in the shape of
 *  Google Search Console's "Date range" dialog. The caller owns every rule:
 *  which presets and comparisons exist, their dates, the allowed days and
 *  what counts as invalid. Nothing changes until Apply, so one Apply is one
 *  new request. */
export function DateRangeDialog({
  value,
  presets,
  compareOptions,
  periodBounds,
  compareBounds,
  validate,
  onApply,
  className,
}: {
  value: DateRangeValue;
  presets: PeriodPreset[];
  compareOptions: (period: PeriodChoice) => CompareOption[];
  periodBounds: Bounds;
  compareBounds?: Bounds;
  validate: (value: DateRangeValue) => DateRangeErrors;
  onApply: (value: DateRangeValue) => void;
  className?: string;
}) {
  const [open, setOpen] = useState(false);
  const [tab, setTab] = useState("range");
  const [draft, setDraft] = useState(value);
  const errors = validate(draft);
  // The caller words its own rules; a day that is not a real date, or a
  // window that ends before it starts, is never applied whatever it says.
  const problem =
    errors.period ??
    errors.compare ??
    (isWindow(draft.period) && isWindow(draft.compare)
      ? null
      : "Enter valid start and end dates, in order.");
  const options = isWindow(draft.period) ? compareOptions(draft.period) : [];
  const customOption = options.find((option) => option.custom);
  const compareLimit = compareBounds ?? periodBounds;
  const dayBeforeReport = isWindow(draft.period)
    ? addDays(draft.period.startDate, -1)
    : undefined;
  const lastComparisonDay =
    dayBeforeReport && (!compareLimit.max || dayBeforeReport < compareLimit.max)
      ? dayBeforeReport
      : compareLimit.max;

  // After the period changes, the comparison follows it: a custom window
  // stays while it still works, anything else moves to the option the new
  // period prefers, or the same kind of comparison, or the first available.
  const followPeriod = (period: PeriodChoice, compare: CompareChoice) => {
    if (!isWindow(period)) return compare;
    const available = compareOptions(period).filter(
      (option) => !option.disabledReason,
    );
    const same = available.find((option) => option.mode === compare.mode);
    if (same?.custom && !validate({ period, compare }).compare) return compare;
    const next =
      available.find((option) => option.preferred) ??
      (same?.custom ? undefined : same) ??
      available.find((option) => !option.custom) ??
      available[0];
    return next ? { mode: next.mode, ...next.dates } : compare;
  };

  const setPeriod = (period: PeriodChoice) =>
    setDraft({ period, compare: followPeriod(period, draft.compare) });

  const choosePreset = (key: string) => {
    if (key === "custom") {
      setPeriod({ ...draft.period, key });
      return;
    }
    const preset = presets.find((item) => item.key === key);
    if (preset && !preset.disabledReason) setPeriod({ key, ...preset.dates });
  };

  const chooseCompare = (mode: string) => {
    const option = options.find((item) => item.mode === mode);
    if (!option || option.disabledReason) return;
    const dates =
      option.custom && draft.compare.mode === mode
        ? draft.compare
        : option.dates;
    setDraft({
      ...draft,
      compare: { mode, startDate: dates.startDate, endDate: dates.endDate },
    });
  };

  const editPeriod = (dates: Partial<DateWindow>) =>
    setPeriod({ ...draft.period, key: "custom", ...dates });

  const editCompare = (dates: Partial<DateWindow>) =>
    setDraft({
      ...draft,
      compare: {
        ...draft.compare,
        mode: customOption?.mode ?? draft.compare.mode,
        ...dates,
      },
    });

  const periodInputs = (
    <DatePair
      label="Period"
      value={draft.period}
      bounds={periodBounds}
      invalid={Boolean(errors.period)}
      onChange={editPeriod}
    />
  );

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (next) {
          setDraft(value);
          setTab("range");
        }
        setOpen(next);
      }}
    >
      <DialogTrigger
        render={
          <Button
            type="button"
            size="sm"
            variant="outline"
            className={cn("h-8 gap-2 font-normal tabular-nums", className)}
          />
        }
      >
        <CalendarDays className="size-4 shrink-0 text-muted-foreground" />
        <span className="min-w-0 truncate">
          {formatDateRange(value.period)}
          <span className="text-muted-foreground">
            {" "}
            · vs {formatDateRange(value.compare)}
          </span>
        </span>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Date range</DialogTitle>
        </DialogHeader>
        {isWindow(draft.period) && isWindow(draft.compare) ? (
          <dl className="grid gap-2 rounded-lg bg-muted/50 p-3 text-sm sm:grid-cols-2">
            <div>
              <dt className="text-xs text-muted-foreground">Report dates</dt>
              <dd>{formatDateRange(draft.period)}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Compare with</dt>
              <dd>{formatDateRange(draft.compare)}</dd>
            </div>
          </dl>
        ) : null}
        <Tabs value={tab} onValueChange={setTab}>
          <TabsList className="w-full">
            <TabsTrigger value="range">Date range</TabsTrigger>
            <TabsTrigger value="compare">Compare</TabsTrigger>
          </TabsList>
          {tab === "range" ? (
            <div role="tabpanel" aria-label="Date range" className="pt-2">
              <RadioGroup
                aria-label="Date range"
                value={draft.period.key}
                onValueChange={(next) => choosePreset(String(next))}
              >
                {presets.map((preset) => (
                  <Choice
                    key={preset.key}
                    value={preset.key}
                    label={preset.label}
                    caption={formatDateRange(preset.dates)}
                    disabledReason={preset.disabledReason}
                    onPick={choosePreset}
                  />
                ))}
                <Choice
                  value="custom"
                  label="Custom"
                  onPick={choosePreset}
                  extra={
                    draft.period.key === "custom" ? periodInputs : undefined
                  }
                />
              </RadioGroup>
            </div>
          ) : (
            <div role="tabpanel" aria-label="Compare" className="pt-2">
              <RadioGroup
                aria-label="Compare"
                value={draft.compare.mode}
                onValueChange={(next) => chooseCompare(String(next))}
              >
                {options.length === 0 ? (
                  <p className="text-sm text-muted-foreground">
                    Enter valid period dates to see the comparisons.
                  </p>
                ) : null}
                {options.map((option) => (
                  <Choice
                    key={option.mode}
                    value={option.mode}
                    label={option.label}
                    caption={
                      option.custom ? undefined : formatDateRange(option.dates)
                    }
                    note={option.note}
                    disabledReason={option.disabledReason}
                    onPick={chooseCompare}
                    extra={
                      option.custom && draft.compare.mode === option.mode ? (
                        <DatePair
                          label="Comparison"
                          value={draft.compare}
                          bounds={{
                            min: compareLimit.min,
                            max: lastComparisonDay,
                          }}
                          invalid={Boolean(errors.compare)}
                          onChange={editCompare}
                        />
                      ) : undefined
                    }
                  />
                ))}
              </RadioGroup>
            </div>
          )}
        </Tabs>
        {problem ? (
          <p role="alert" className="text-sm text-destructive">
            {problem}
          </p>
        ) : null}
        <DialogFooter>
          <DialogClose render={<Button type="button" variant="outline" />}>
            Cancel
          </DialogClose>
          <Button
            type="button"
            disabled={problem !== null}
            onClick={() => {
              onApply(draft);
              setOpen(false);
            }}
          >
            Apply
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** A radio row. Clicking its text picks it too. */
function Choice({
  value,
  label,
  caption,
  note,
  disabledReason,
  extra,
  onPick,
}: {
  value: string;
  label: string;
  caption?: string;
  note?: string;
  disabledReason?: string;
  extra?: ReactNode;
  onPick: (value: string) => void;
}) {
  const disabled = Boolean(disabledReason);
  return (
    <div className="space-y-2">
      <div
        className={cn(
          "flex items-start gap-3 rounded-md py-1",
          !disabled && "cursor-pointer",
          disabled && "opacity-60",
        )}
        onClick={() => {
          if (!disabled) onPick(value);
        }}
      >
        <RadioGroupItem
          value={value}
          aria-label={label}
          disabled={disabled}
          className="mt-0.5"
        />
        <span className="min-w-0 text-sm">
          {label}
          {caption ? (
            <span className="block text-xs text-muted-foreground tabular-nums">
              {caption}
            </span>
          ) : null}
          {disabledReason || note ? (
            <span className="block text-xs text-muted-foreground">
              {disabledReason ?? note}
            </span>
          ) : null}
        </span>
      </div>
      {extra ? <div className="pl-7">{extra}</div> : null}
    </div>
  );
}

/** One calendar for the two fields, with date-only values shared by all reports. */
function DatePair({
  label,
  value,
  bounds,
  invalid,
  onChange,
}: {
  label: string;
  value: DateWindow;
  bounds: Bounds;
  invalid: boolean;
  onChange: (dates: Partial<DateWindow>) => void;
}) {
  const [field, setField] = useState<keyof DateWindow | null>(null);
  const calendarTrigger = useRef<HTMLButtonElement>(null);
  const min = bounds.min ? calendarDay(bounds.min) : undefined;
  const max = bounds.max ? calendarDay(bounds.max) : undefined;
  const selected = field ? calendarDay(value[field]) : undefined;
  const initialMonth =
    selected && (!min || selected >= min) && (!max || selected <= max)
      ? selected
      : (max ?? min);
  return (
    <div className="space-y-2">
      <div className="grid gap-2 sm:grid-cols-2">
        {(["startDate", "endDate"] as const).map((key) => {
          const name = key === "startDate" ? "Start date" : "End date";
          return (
            <div key={key} className="flex items-end gap-1">
              <label className="grid min-w-0 flex-1 gap-1 text-xs text-muted-foreground">
                {name}
                <Input
                  aria-label={`${label} ${name.toLowerCase()}`}
                  aria-invalid={invalid || undefined}
                  placeholder="YYYY-MM-DD"
                  maxLength={10}
                  value={value[key]}
                  onChange={(event) => onChange({ [key]: event.target.value })}
                />
              </label>
              <Button
                type="button"
                variant="outline"
                size="icon"
                aria-label={`Pick ${label.toLowerCase()} ${name.toLowerCase()}`}
                aria-expanded={field === key}
                onClick={(event) => {
                  calendarTrigger.current = event.currentTarget;
                  setField(field === key ? null : key);
                }}
              >
                <CalendarDays aria-hidden />
              </Button>
            </div>
          );
        })}
      </div>
      {field ? (
        <DayPicker
          key={field}
          mode="single"
          autoFocus
          required
          timeZone="UTC"
          defaultMonth={initialMonth}
          startMonth={min}
          endMonth={max}
          captionLayout="dropdown"
          navLayout="after"
          selected={selected}
          disabled={[
            ...(min ? [{ before: min }] : []),
            ...(max ? [{ after: max }] : []),
          ]}
          onSelect={(day) => {
            onChange({ [field]: toIsoDay(day) });
            setField(null);
            calendarTrigger.current?.focus();
          }}
          classNames={{
            root: "w-fit max-w-full rounded-lg border bg-card p-2 text-sm",
            months: "relative",
            month_caption: "flex min-h-8 items-center pr-16",
            caption_label: "font-medium",
            dropdowns: "flex gap-1",
            dropdown_root:
              "relative rounded-md px-1 py-1 focus-within:ring-2 focus-within:ring-ring",
            dropdown: "absolute inset-0 cursor-pointer opacity-0",
            nav: "absolute right-0 top-0 z-10 flex",
            button_previous:
              "grid size-8 place-items-center rounded-md hover:bg-muted disabled:opacity-30",
            button_next:
              "grid size-8 place-items-center rounded-md hover:bg-muted disabled:opacity-30",
            chevron: "size-4 fill-current",
            month_grid: "border-separate border-spacing-0.5",
            weekday: "h-7 text-xs font-normal text-muted-foreground",
            day_button:
              "grid size-7 place-items-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring sm:size-8",
            selected:
              "[&>button]:bg-primary [&>button]:text-primary-foreground",
            disabled: "text-muted-foreground opacity-40",
          }}
        />
      ) : null}
    </div>
  );
}

function calendarDay(value: string): Date | undefined {
  if (!isWindow({ startDate: value, endDate: value })) return undefined;
  return new TZDate(`${value}T00:00:00Z`, "UTC");
}
