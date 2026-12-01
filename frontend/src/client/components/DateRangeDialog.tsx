import { useState, type ReactNode } from "react";
import { CalendarDays } from "lucide-react";
import { cn } from "cn";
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
  formatDateRange,
  isWindow,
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
                        <div className="flex flex-wrap items-center gap-2">
                          {periodInputs}
                          <span className="text-sm text-muted-foreground">
                            vs.
                          </span>
                          <DatePair
                            label="Comparison"
                            value={draft.compare}
                            bounds={compareBounds ?? periodBounds}
                            invalid={Boolean(errors.compare)}
                            onChange={editCompare}
                          />
                        </div>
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

/** Start and end day inputs. The browser's own calendar opens from each. */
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
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Input
        type="date"
        aria-label={`${label} start date`}
        aria-invalid={invalid || undefined}
        className="h-8 w-auto"
        min={bounds.min}
        max={bounds.max}
        value={value.startDate}
        onChange={(event) => onChange({ startDate: event.target.value })}
      />
      <span aria-hidden className="text-muted-foreground">
        –
      </span>
      <Input
        type="date"
        aria-label={`${label} end date`}
        aria-invalid={invalid || undefined}
        className="h-8 w-auto"
        min={bounds.min}
        max={bounds.max}
        value={value.endDate}
        onChange={(event) => onChange({ endDate: event.target.value })}
      />
    </div>
  );
}
