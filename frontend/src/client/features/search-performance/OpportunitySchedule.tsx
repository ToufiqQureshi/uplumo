import { useRef } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Play } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/client/components/ui/select";
import { Spinner } from "@/client/components/ui/spinner";
import { Switch } from "@/client/components/ui/switch";
import {
  lacksCreditsForNextRun,
  nextRunLine,
  runNotice,
  WEEKDAYS,
  weekdayLabel,
} from "@/client/features/search-performance/opportunities";
import {
  opportunitiesQueryKey,
  saveSchedule,
  startFreeRun,
  type OpportunitiesOverview,
} from "@/client/features/search-performance/opportunitiesApi";
import { getStandardErrorMessage } from "@/client/lib/error-messages";

const WEEKDAY_ITEMS = WEEKDAYS.map((day) => ({
  value: String(day.value),
  label: day.label,
}));

/** The schedule, in the customer's terms: on or off, which day, and the exact
 *  most a run can charge, shown before anything is switched on. */
export function OpportunitySchedule({
  projectId,
  overview,
}: {
  projectId: string;
  overview: OpportunitiesOverview;
}) {
  const queryClient = useQueryClient();
  const { schedule, latestRun } = overview;
  const refresh = (data: Partial<OpportunitiesOverview>) =>
    queryClient.setQueryData(
      opportunitiesQueryKey(projectId),
      (current?: OpportunitiesOverview) =>
        current ? { ...current, ...data } : current,
    );
  const save = useMutation({
    meta: { errorToast: false },
    mutationFn: (input: { enabled: boolean; weekday: number }) =>
      saveSchedule(projectId, input),
    onSuccess: (next) => refresh({ schedule: next }),
    onError: (error) => toast.error(getStandardErrorMessage(error)),
  });
  // Two clicks in one tick would both see the button enabled; the lock makes
  // them one request (the server refuses a second start as well).
  const starting = useRef(false);
  const runFree = useMutation({
    meta: { errorToast: false },
    // Starts the website's one free run. Never retried: a second start is
    // refused by the server, and a failed one asks the customer to click.
    mutationFn: () => startFreeRun(projectId),
    onSuccess: (run) => refresh({ latestRun: run, freeRunAvailable: false }),
    onError: (error) => toast.error(getStandardErrorMessage(error)),
    onSettled: () => {
      starting.current = false;
    },
  });
  const running = latestRun?.status === "running";
  const notice = latestRun ? runNotice(latestRun) : null;
  const next = nextRunLine({
    nextRun: schedule.nextRun,
    maxCredits: schedule.maxCredits,
    credits: overview.credits,
  });
  const short =
    schedule.enabled &&
    lacksCreditsForNextRun(schedule.maxCredits, overview.credits);
  const costText =
    schedule.maxCredits > 0
      ? `Every ${weekdayLabel(schedule.weekday)}, at most ${schedule.maxCredits} credits.`
      : `Every ${weekdayLabel(schedule.weekday)}. This market has no paid data, so it uses no credits.`;
  return (
    <section className="space-y-3 rounded-xl border bg-card p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 space-y-1">
          <h2 className="text-base font-semibold">Weekly opportunities</h2>
          <p className="text-sm text-muted-foreground">
            Each week Uplumo picks the {overview.weeklyLimit} best things to do
            on this website from your Search Console data, adds search volume,
            difficulty and what the top results do, and writes the steps.
          </p>
        </div>
        <label className="flex items-center gap-2 text-sm font-medium">
          <Switch
            checked={schedule.enabled}
            disabled={save.isPending}
            aria-label="Run every week"
            onCheckedChange={(enabled) =>
              save.mutate({ enabled, weekday: schedule.weekday })
            }
          />
          {schedule.enabled ? "On" : "Off"}
        </label>
      </div>

      <div className="flex flex-wrap items-center gap-2 text-sm">
        <span>Run every</span>
        <Select
          items={WEEKDAY_ITEMS}
          value={String(schedule.weekday)}
          onValueChange={(value) => {
            if (value == null) return;
            save.mutate({ enabled: schedule.enabled, weekday: Number(value) });
          }}
        >
          <SelectTrigger
            size="sm"
            className="w-36"
            aria-label="Day of the week"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {WEEKDAY_ITEMS.map((option) => (
              <SelectItem key={option.value} value={option.value}>
                {option.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <span className="text-muted-foreground">(UTC)</span>
        {save.isPending ? (
          <Spinner className="size-4 text-muted-foreground" />
        ) : null}
      </div>

      <p className="text-sm font-medium">{costText}</p>
      {!schedule.enabled ? (
        <p className="text-sm text-muted-foreground">
          It is off. Nothing is bought until you switch it on. The first run is
          the next time your chosen day comes round.
        </p>
      ) : null}
      {next ? (
        <p className="flex flex-wrap items-center gap-2 text-sm">
          {schedule.nextRunTomorrow ? (
            <Badge variant="secondary">Tomorrow</Badge>
          ) : null}
          {next}
        </p>
      ) : null}
      {short ? (
        <p role="alert" className="text-sm text-destructive">
          You do not have enough credits for the next run. It will be skipped
          whole, with nothing charged.
        </p>
      ) : null}

      {overview.freeRunAvailable && overview.gscConnected ? (
        <div className="flex flex-wrap items-center gap-3 rounded-lg border bg-muted/40 p-3">
          <Button
            size="sm"
            disabled={runFree.isPending || running}
            onClick={() => {
              if (starting.current) return;
              starting.current = true;
              runFree.mutate();
            }}
          >
            <Play data-icon="inline-start" aria-hidden />
            Run now (free)
          </Button>
          <span className="text-sm text-muted-foreground">
            The first run on this website costs you no credits. After it, runs
            happen on your schedule.
          </span>
        </div>
      ) : null}

      {notice ? (
        <p className="flex items-center gap-2 text-sm text-muted-foreground">
          {running ? <Spinner className="size-4" /> : null}
          {notice}
        </p>
      ) : null}
    </section>
  );
}
