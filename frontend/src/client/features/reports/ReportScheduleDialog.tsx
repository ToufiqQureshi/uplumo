import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { CalendarClock } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/client/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/client/components/ui/dialog";
import { Input } from "@/client/components/ui/input";
import { Switch } from "@/client/components/ui/switch";
import type { Layout } from "./reportLayout";
import {
  deleteSchedule,
  formatScheduleDate,
  formatScheduleMonth,
  getSchedule,
  parseRecipients,
  saveSchedule,
  scheduleQueryKey,
  type ReportScheduleState,
} from "./reportScheduleApi";

/** "Email every month" in the builder's save area. The schedule keeps the
 *  design shown now and sends last month's report on the 4th. */
export function ReportScheduleButton({
  projectId,
  layout,
}: {
  projectId: string;
  layout: Layout;
}) {
  const [open, setOpen] = useState(false);
  const state = useQuery({
    queryKey: scheduleQueryKey(projectId),
    queryFn: () => getSchedule(projectId),
    retry: false,
  });
  const active = state.data?.schedule?.enabled === true;
  return (
    <>
      <Button
        variant="outline"
        size="sm"
        className="h-9"
        disabled={state.isPending}
        onClick={() => setOpen(true)}
      >
        <CalendarClock data-icon="inline-start" />
        {active ? "Emailed monthly" : "Email every month"}
      </Button>
      {open ? (
        <ScheduleDialog
          projectId={projectId}
          layout={layout}
          state={state.data}
          onClose={() => setOpen(false)}
        />
      ) : null}
    </>
  );
}

export function ScheduleDialog({
  projectId,
  layout,
  state,
  onClose,
}: {
  projectId: string;
  layout: Layout;
  state: ReportScheduleState | undefined;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const schedule = state?.schedule ?? null;
  const [recipients, setRecipients] = useState(
    schedule?.recipients.join(", ") ?? "",
  );
  const [enabled, setEnabled] = useState(schedule?.enabled ?? true);
  const parsed = parseRecipients(recipients);
  const paid = state?.paid ?? true;
  const available = state?.available ?? true;

  const finish = (next: ReportScheduleState, message: string) => {
    queryClient.setQueryData(scheduleQueryKey(projectId), next);
    toast.success(message);
    onClose();
  };
  const save = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () =>
      saveSchedule(projectId, { layout, recipients: parsed.emails, enabled }),
    onSuccess: (next) =>
      finish(
        next,
        next.schedule?.enabled && next.schedule.nextSendAt
          ? `First email on ${formatScheduleDate(next.schedule.nextSendAt)}`
          : "Schedule saved. It is switched off.",
      ),
  });
  const remove = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () => deleteSchedule(projectId),
    onSuccess: (next) => finish(next, "Monthly email removed"),
  });
  const busy = save.isPending || remove.isPending;
  const blockedByPlan = !paid && enabled;
  const lastSent = schedule?.runs.find((run) => run.status === "sent");
  const failed = schedule?.runs[0]?.status === "failed";
  const error = save.error ?? remove.error;

  return (
    <Dialog open onOpenChange={(next) => !next && !busy && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Email this report every month</DialogTitle>
          <DialogDescription>
            Sent on the 4th of each month with last month's report, compared
            with the month before. It uses the design shown now and no credits.
          </DialogDescription>
        </DialogHeader>
        {!available ? (
          <p role="status" className="text-sm text-muted-foreground">
            Monthly emails are not set up on this server yet.
          </p>
        ) : null}
        {available && !paid ? (
          <p role="status" className="text-sm text-muted-foreground">
            Monthly report emails need a paid plan.{" "}
            <Link to="/billing/plan" className="underline underline-offset-4">
              See plans
            </Link>
          </p>
        ) : null}
        <div className="space-y-1.5">
          <label htmlFor="schedule-recipients" className="text-sm font-medium">
            Send to
          </label>
          <Input
            id="schedule-recipients"
            value={recipients}
            placeholder="client@example.com, boss@example.com"
            aria-invalid={parsed.error ? true : undefined}
            onChange={(event) => setRecipients(event.target.value)}
          />
          <p
            role={parsed.error ? "alert" : undefined}
            className={
              parsed.error
                ? "text-xs text-destructive"
                : "text-xs text-muted-foreground"
            }
          >
            {parsed.error ??
              "Up to 5 addresses, separated by commas. They can reply to you."}
          </p>
        </div>
        <label className="flex items-center justify-between gap-3 text-sm">
          <span className="font-medium">Send every month</span>
          <Switch checked={enabled} onCheckedChange={setEnabled} />
        </label>
        {schedule ? (
          <ul className="space-y-0.5 text-xs text-muted-foreground">
            {schedule.enabled && schedule.nextSendAt ? (
              <li>Next email: {formatScheduleDate(schedule.nextSendAt)}</li>
            ) : (
              <li>Switched off</li>
            )}
            <li>
              {lastSent
                ? `Last sent: ${formatScheduleMonth(lastSent.month)} report`
                : "Nothing sent yet"}
            </li>
            {failed ? (
              <li className="text-destructive">
                The latest month could not be sent.
              </li>
            ) : null}
          </ul>
        ) : null}
        {error ? (
          <p role="alert" className="text-sm text-destructive">
            {error.message}
          </p>
        ) : null}
        <DialogFooter>
          {schedule ? (
            <Button
              variant="ghost"
              className="text-destructive sm:mr-auto"
              disabled={busy}
              onClick={() => remove.mutate()}
            >
              Delete schedule
            </Button>
          ) : null}
          <Button variant="ghost" disabled={busy} onClick={onClose}>
            Cancel
          </Button>
          <Button
            disabled={
              busy ||
              !available ||
              blockedByPlan ||
              parsed.emails.length === 0 ||
              parsed.error !== null
            }
            onClick={() => save.mutate()}
          >
            {save.isPending ? "Saving…" : "Save schedule"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** One quiet line above the reports list when a monthly email is on. */
export function ReportScheduleLine({ projectId }: { projectId: string }) {
  const state = useQuery({
    queryKey: scheduleQueryKey(projectId),
    queryFn: () => getSchedule(projectId),
    retry: false,
  });
  const schedule = state.data?.schedule;
  if (!schedule?.enabled) return null;
  const count = schedule.recipients.length;
  return (
    <p className="text-sm text-muted-foreground">
      <CalendarClock className="mr-1.5 inline size-4 align-text-bottom" />
      Emails {count} {count === 1 ? "person" : "people"} on the 4th of each
      month
    </p>
  );
}
