import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { CheckCircle2, Loader2, XCircle } from "lucide-react";
import { Button } from "@/client/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import {
  approveTask,
  dismissTask,
  getTasks,
  tasksKey,
  type Task,
} from "./growmyAgentApi";
import { shortDate } from "./growmyView";

const TITLES: Record<Task["kind"], string> = {
  site_audit: "Run a full site audit",
};

/**
 * GrowMy's work: what it proposes, waiting for the owner's approval, and
 * what it is doing or has done. Nothing starts without a click here.
 */
export function GrowMyWork({ projectId }: { projectId: string }) {
  const client = useQueryClient();
  const tasks = useQuery({
    queryKey: tasksKey(projectId),
    queryFn: () => getTasks(projectId),
    retry: false,
    // While an audit runs, its status is a free read of one row.
    refetchInterval: (q) =>
      q.state.data?.tasks.some((t) => t.status === "running") ? 15000 : false,
  });
  const save = (next: { tasks: Task[] }) =>
    client.setQueryData(tasksKey(projectId), next);
  const approve = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: (id: string) => approveTask(projectId, id),
    onSuccess: save,
  });
  const dismiss = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: (id: string) => dismissTask(projectId, id),
    onSuccess: save,
  });
  const list = (tasks.data?.tasks ?? []).filter(
    (t) => t.status !== "dismissed",
  );
  if (list.length === 0) return null;
  const busy = approve.isPending || dismiss.isPending;
  const failed = approve.error ?? dismiss.error;

  return (
    <Card>
      <CardHeader>
        <CardTitle>GrowMy's work</CardTitle>
        <CardDescription>
          GrowMy proposes; nothing runs until you approve it.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <ul className="space-y-3">
          {list.map((t) => (
            <TaskRow
              key={t.id}
              projectId={projectId}
              task={t}
              busy={busy}
              onApprove={() => approve.mutate(t.id)}
              onDismiss={() => dismiss.mutate(t.id)}
            />
          ))}
        </ul>
        {failed ? (
          <p role="alert" className="text-sm text-destructive">
            {getStandardErrorMessage(failed)}
          </p>
        ) : null}
      </CardContent>
    </Card>
  );
}

function TaskRow(props: {
  projectId: string;
  task: Task;
  busy: boolean;
  onApprove: () => void;
  onDismiss: () => void;
}) {
  const navigate = useNavigate();
  const { task } = props;
  const openAudit = () =>
    void navigate({
      to: "/p/$projectId/audit",
      params: { projectId: props.projectId },
    });
  return (
    <li className="space-y-2 rounded-lg border p-4">
      <div className="flex items-center gap-2">
        {task.status === "running" ? (
          <Loader2 className="size-4 animate-spin" aria-hidden />
        ) : task.status === "done" ? (
          <CheckCircle2 className="size-4 text-primary" aria-hidden />
        ) : task.status === "failed" ? (
          <XCircle className="size-4 text-destructive" aria-hidden />
        ) : null}
        <p className="font-medium">{TITLES[task.kind]}</p>
      </div>
      {task.reason ? (
        <p className="text-sm text-muted-foreground">{task.reason}</p>
      ) : null}
      {task.status === "proposed" ? (
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" disabled={props.busy} onClick={props.onApprove}>
            Approve
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={props.busy}
            onClick={props.onDismiss}
          >
            Not now
          </Button>
          <span className="text-xs text-muted-foreground">
            Cost: no credits. Uplumo's own crawler reads your pages.
          </span>
        </div>
      ) : task.status === "running" ? (
        <p className="text-sm">
          Auditing your website. This takes a few minutes.{" "}
          <button
            type="button"
            className="text-primary underline underline-offset-2"
            onClick={openAudit}
          >
            Watch it in Site Audit
          </button>
        </p>
      ) : task.status === "done" ? (
        <div className="flex flex-wrap items-center gap-3">
          <p className="text-sm text-muted-foreground">
            Site audit finished {shortDate(task.updatedAt)}.
          </p>
          <Button size="sm" variant="outline" onClick={openAudit}>
            See the results
          </Button>
        </div>
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <p role="alert" className="text-sm text-destructive">
            {task.error}
          </p>
          <Button
            size="sm"
            variant="ghost"
            disabled={props.busy}
            onClick={props.onDismiss}
          >
            Dismiss
          </Button>
        </div>
      )}
    </li>
  );
}
