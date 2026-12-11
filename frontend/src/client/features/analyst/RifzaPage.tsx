import { useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { toast } from "sonner";
import { PageHeader } from "@/client/components/PageHeader";
import { Button } from "@/client/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import { Input } from "@/client/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/client/components/ui/select";
import { Switch } from "@/client/components/ui/switch";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import {
  formatScheduleDate,
  parseRecipients,
} from "@/client/features/reports/reportScheduleApi";
import {
  analystKey,
  getOverview,
  saveSchedule,
  WEEKDAYS,
  type AnalystOverview,
} from "./analystApi";
import { getReport, reportKey } from "./growmyAgentApi";
import { GrowMyReport } from "./GrowMyReport";
import { GrowMyWork } from "./GrowMyWork";
import { daysLeft, RifzaAddOnCard } from "./RifzaAddOnCard";
import { GrowMyMemory } from "./GrowMyMemory";
import { RifzaChat, type QuickItems } from "./RifzaChat";
import { useCanManageBilling } from "@/client/features/team/organizationQueries";

// Passed to Select as items so the closed trigger shows "Monday", not "1".
const WEEKDAY_ITEMS = WEEKDAYS.map((label, index) => ({
  value: String(index),
  label,
}));

/** The day GrowMy's weekly email goes out. */
export function WeekdaySelect({
  weekday,
  disabled,
  onChange,
}: {
  weekday: number;
  disabled?: boolean;
  onChange: (weekday: number) => void;
}) {
  return (
    <Select
      items={WEEKDAY_ITEMS}
      value={String(weekday)}
      disabled={disabled}
      onValueChange={(value) => {
        if (value !== null) onChange(Number(value));
      }}
    >
      <SelectTrigger className="w-40" aria-label="Day">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {WEEKDAY_ITEMS.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

/**
 * GrowMy's page. GrowMy works as an agent: its report says what changed,
 * why it matters and what to do; its work list holds what it proposes for
 * your approval; the chat and what it knows sit beside them. Opening the
 * page spends nothing.
 */
export function RifzaPage({ projectId }: { projectId: string }) {
  const canManageBilling = useCanManageBilling();
  const overview = useQuery({
    queryKey: analystKey(projectId),
    queryFn: () => getOverview(projectId),
    retry: false,
  });
  const reportState = useQuery({
    queryKey: reportKey(projectId),
    queryFn: () => getReport(projectId),
    retry: false,
    enabled: overview.data?.allowed === true,
  });
  const [prefill, setPrefill] = useState<{ text: string; at: number } | null>(
    null,
  );
  const chatRef = useRef<HTMLDivElement>(null);
  const data = overview.data;
  const findings = reportState.data?.latest?.report?.findings;
  const quick: QuickItems | null = findings
    ? {
        actions: findings.filter((f) => f.group === "action"),
        wins: findings.filter((f) => f.group === "win"),
        watch: findings.filter((f) => f.group === "watch"),
      }
    : (data?.latest?.brief ?? null);
  const ask = (text: string) => {
    setPrefill({ text, at: Date.now() });
    chatRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
  };

  return (
    <div className="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-6">
      <PageHeader
        title="GrowMy"
        description="Your AI SEO agent. GrowMy reads your Google data, rankings, opportunities and site audit, tells you what changed and why, proposes the work, and does it once you approve."
      />
      {overview.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {getStandardErrorMessage(overview.error)}
        </p>
      ) : null}
      {data && !data.allowed ? (
        <RifzaAddOnCard canManageBilling={canManageBilling} />
      ) : null}
      {data?.addOn?.active &&
      !data.addOn.unlimited &&
      data.addOn.activeUntil ? (
        <p role="status" className="text-sm text-muted-foreground">
          GrowMy add-on: {daysLeft(data.addOn.activeUntil)} days and{" "}
          {data.addOn.creditsLeft.toLocaleString("en-US")} GrowMy credits left.{" "}
          <Link
            to="/billing"
            hash="rifza"
            className="underline underline-offset-4"
          >
            Renew
          </Link>
        </p>
      ) : null}
      {data?.allowed ? (
        <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_400px]">
          <div className="min-w-0 space-y-6">
            <GrowMyReport projectId={projectId} onAsk={ask} />
            <GrowMyWork projectId={projectId} />
          </div>
          <aside className="min-w-0 space-y-6">
            <div ref={chatRef} className="scroll-mt-4">
              <RifzaChat
                projectId={projectId}
                brief={quick}
                prefill={prefill}
              />
            </div>
            <GrowMyMemory projectId={projectId} />
          </aside>
        </div>
      ) : null}
      {data ? (
        <ScheduleCard
          key={JSON.stringify(data.schedule)}
          projectId={projectId}
          state={data}
        />
      ) : null}
      {data && data.history.some((r) => r.trigger === "schedule") ? (
        <History state={data} />
      ) : null}
    </div>
  );
}

function ScheduleCard({
  projectId,
  state,
}: {
  projectId: string;
  state: AnalystOverview;
}) {
  const client = useQueryClient();
  const [recipients, setRecipients] = useState(
    state.schedule.recipients.join(", "),
  );
  const [weekday, setWeekday] = useState(state.schedule.weekday);
  const [enabled, setEnabled] = useState(state.schedule.enabled);
  const parsed = parseRecipients(recipients);
  const save = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () =>
      saveSchedule(projectId, { enabled, weekday, recipients: parsed.emails }),
    onSuccess: (next) => {
      client.setQueryData(analystKey(projectId), next);
      toast.success(
        next.schedule.enabled && next.schedule.nextSendAt
          ? `First email on ${formatScheduleDate(next.schedule.nextSendAt)}`
          : "Saved. The weekly email is off.",
      );
    },
  });
  const disabled = !state.available || !state.allowed;

  return (
    <Card>
      <CardHeader>
        <CardTitle>Weekly email</CardTitle>
        <CardDescription>
          GrowMy emails the brief after 08:00 UTC on the day you choose. Weeks
          with nothing to report send nothing.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {!state.available ? (
          <p role="status" className="text-sm text-muted-foreground">
            The weekly email is not set up on this server yet. You can still
            preview the brief.
          </p>
        ) : null}
        <div className="space-y-1.5">
          <label htmlFor="rifza-recipients" className="text-sm font-medium">
            Send to
          </label>
          <Input
            id="rifza-recipients"
            value={recipients}
            disabled={disabled}
            placeholder="you@example.com, team@example.com"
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
            {parsed.error ?? "Up to 5 addresses. Replies come to you."}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-4">
          <WeekdaySelect
            weekday={weekday}
            disabled={disabled}
            onChange={setWeekday}
          />
          <label className="flex items-center gap-2 text-sm">
            <Switch
              checked={enabled}
              disabled={disabled}
              onCheckedChange={setEnabled}
            />
            Send every week
          </label>
          <Button
            variant="outline"
            disabled={
              disabled ||
              save.isPending ||
              parsed.error != null ||
              (enabled && parsed.emails.length === 0)
            }
            onClick={() => save.mutate()}
          >
            Save
          </Button>
        </div>
        {state.schedule.enabled && state.schedule.nextSendAt ? (
          <p className="text-xs text-muted-foreground">
            Next email: {formatScheduleDate(state.schedule.nextSendAt)}
          </p>
        ) : null}
        {save.isError ? (
          <p role="alert" className="text-sm text-destructive">
            {getStandardErrorMessage(save.error)}
          </p>
        ) : null}
      </CardContent>
    </Card>
  );
}

const STATUS: Record<string, string> = {
  sent: "Emailed",
  skipped: "Not sent",
  failed: "Could not send",
  pending: "Sending",
};

function History({ state }: { state: AnalystOverview }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Past weeks</CardTitle>
      </CardHeader>
      <CardContent>
        <ul className="divide-y text-sm">
          {state.history
            .filter((r) => r.trigger === "schedule")
            .map((r) => (
              <li key={r.id} className="flex justify-between gap-4 py-2">
                <span>{r.brief?.headline ?? r.week}</span>
                <span className="shrink-0 text-muted-foreground">
                  {STATUS[r.status] ?? r.status}
                  {r.error ? ` · ${r.error}` : ""}
                </span>
              </li>
            ))}
        </ul>
      </CardContent>
    </Card>
  );
}
