import { useState } from "react";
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
  formatChange,
  formatCount,
  formatPeriod,
  getOverview,
  previewBrief,
  saveSchedule,
  WEEKDAYS,
  type AnalystOverview,
  type Brief,
  type BriefItem,
} from "./analystApi";
import { daysLeft, RifzaAddOnCard } from "./RifzaAddOnCard";
import { GrowMyMemory } from "./GrowMyMemory";
import { RifzaChat } from "./RifzaChat";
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

/** GrowMy's page: this week's brief and the weekly email. Nothing here spends
 *  credits: the brief is built from free reads and stored data. */
export function RifzaPage({ projectId }: { projectId: string }) {
  const client = useQueryClient();
  const canManageBilling = useCanManageBilling();
  const overview = useQuery({
    queryKey: analystKey(projectId),
    queryFn: () => getOverview(projectId),
    retry: false,
  });
  const preview = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () => previewBrief(projectId),
    onSuccess: () =>
      client.invalidateQueries({ queryKey: analystKey(projectId) }),
  });
  const data = overview.data;
  const shown = preview.data ?? data?.latest ?? null;

  return (
    <div className="mx-auto w-full max-w-4xl space-y-6 p-4 md:p-6">
      <PageHeader
        title="GrowMy"
        description="Your AI SEO analyst. Every week GrowMy reads your Google data, tracked keywords, opportunities and site audit and tells you what changed and what to do first (no credits). Ask GrowMy anything about your website below."
        actions={
          <Button
            disabled={preview.isPending || data?.allowed === false}
            onClick={() => preview.mutate()}
          >
            {preview.isPending
              ? "Reading your data…"
              : "Preview this week's brief"}
          </Button>
        }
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
      {preview.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {getStandardErrorMessage(preview.error)}
        </p>
      ) : null}
      {shown?.brief ? (
        <BriefView brief={shown.brief} />
      ) : data?.allowed ? (
        <Card>
          <CardContent className="py-8 text-sm text-muted-foreground">
            No brief yet. Click “Preview this week's brief” to see what GrowMy
            finds.
          </CardContent>
        </Card>
      ) : null}
      {data?.allowed ? <GrowMyMemory projectId={projectId} /> : null}
      {data?.allowed ? (
        <RifzaChat projectId={projectId} brief={shown?.brief ?? null} />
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

function BriefView({ brief }: { brief: Brief }) {
  return (
    <Card>
      <CardHeader>
        <CardDescription>
          {formatPeriod(brief.periodStart, brief.periodEnd)}, against the 28
          days before
        </CardDescription>
        <CardTitle className="text-xl leading-snug">{brief.headline}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-6">
        {brief.numbers.length > 0 ? (
          <dl className="grid grid-cols-2 gap-4 md:grid-cols-4">
            {brief.numbers.map((n) => {
              const change = formatChange(n);
              return (
                <div key={n.label} className="space-y-1">
                  <dt className="text-xs text-muted-foreground">{n.label}</dt>
                  <dd className="text-2xl font-semibold tabular-nums">
                    {formatCount(n.value)}
                    {change ? (
                      <span className="ml-2 text-sm font-normal text-muted-foreground">
                        {change}
                      </span>
                    ) : null}
                  </dd>
                </div>
              );
            })}
          </dl>
        ) : null}
        <Section title="Do this week" items={brief.actions} />
        <Section title="Wins" items={brief.wins} />
        <Section title="Watch" items={brief.watch} />
      </CardContent>
    </Card>
  );
}

function Section({ title, items }: { title: string; items: BriefItem[] }) {
  if (items.length === 0) return null;
  return (
    <section className="space-y-2">
      <h2 className="text-sm font-semibold">{title}</h2>
      <ol className="space-y-3">
        {items.map((item) => (
          <li key={item.title} className="rounded-md border p-3">
            <a href={item.path} className="font-medium hover:underline">
              {item.title}
            </a>
            {item.detail ? (
              <p className="mt-1 text-sm text-muted-foreground">
                {item.detail}
              </p>
            ) : null}
          </li>
        ))}
      </ol>
    </section>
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
