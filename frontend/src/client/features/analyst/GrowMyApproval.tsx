import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ShieldCheck } from "lucide-react";
import { Button } from "@/client/components/ui/button";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { approveTurn, type RifzaTurn } from "./rifzaChatApi";

/**
 * GrowMy asks before it buys live data: what it wants, at most how many
 * credits, and the owner's Approve or Not now. Nothing is bought until
 * Approve; one click answers it (the server refuses a second).
 */
export function GrowMyApproval({
  projectId,
  turn,
}: {
  projectId: string;
  turn: RifzaTurn;
}) {
  const client = useQueryClient();
  const answer = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: (approve: boolean) =>
      approveTurn(projectId, { turnId: turn.id, approve }),
    onSettled: () =>
      client.invalidateQueries({ queryKey: ["analyst", projectId] }),
  });
  const approval = turn.approval;
  if (!approval) return null;
  const credits = approval.maxCredits.toLocaleString("en-US");
  const which = turn.fundedBy === "rifza" ? "GrowMy" : "plan";
  const buys = approval.lookups.some((l) => l.tool !== "change_title");
  return (
    <div
      role="group"
      aria-label="GrowMy asks before buying live data"
      className="space-y-3 rounded-lg border border-border bg-background p-3 text-sm"
    >
      <p className="flex items-center gap-2 font-medium">
        <ShieldCheck className="size-4 text-primary" aria-hidden />
        {buys
          ? "GrowMy wants to buy live data for this answer"
          : "GrowMy wants to change your website"}
      </p>
      <ul className="list-disc space-y-1 pl-5 text-muted-foreground">
        {approval.lookups.map((l) => (
          <li key={l.callId}>{l.label}</li>
        ))}
      </ul>
      <p className="text-xs text-muted-foreground">
        {approval.maxCredits > 0
          ? `At most ${credits} ${which} credits for the data, plus a few for GrowMy’s answer. Nothing is bought until you approve.`
          : "Nothing changes until you approve. The old text is kept for undo, and you publish in Fix it."}
      </p>
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          disabled={answer.isPending}
          onClick={() => answer.mutate(true)}
        >
          {answer.isPending && answer.variables
            ? "Working on it…"
            : approval.maxCredits > 0
              ? `Approve (up to ${credits} credits)`
              : "Approve"}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          disabled={answer.isPending}
          onClick={() => answer.mutate(false)}
        >
          Not now
        </Button>
      </div>
      {answer.isError ? (
        <p role="alert" className="text-destructive">
          {getStandardErrorMessage(answer.error)}
        </p>
      ) : null}
    </div>
  );
}
