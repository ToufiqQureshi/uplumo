import { GrowMyAnswer } from "./GrowMyAnswer";
import { GrowMyApproval } from "./GrowMyApproval";
import { toolNames, type RifzaTurn } from "./rifzaChatApi";

// One question and GrowMy's answer, a wait for approval, or the error.

export function TurnView({
  projectId,
  turn,
}: {
  projectId: string;
  turn: RifzaTurn;
}) {
  return (
    <li className="space-y-2">
      <Bubble from="you">{turn.question}</Bubble>
      {turn.status === "done" ? (
        <Bubble from="rifza">
          <GrowMyAnswer projectId={projectId}>{turn.answer}</GrowMyAnswer>
          <p className="mt-2 text-xs text-muted-foreground">
            {turn.tools.length > 0 ? `Used ${toolNames(turn.tools)}. ` : ""}
            {turn.credits > 0
              ? `${turn.credits.toLocaleString("en-US")} ${
                  turn.fundedBy === "rifza" ? "GrowMy" : "plan"
                } credits.`
              : ""}
          </p>
        </Bubble>
      ) : turn.status === "waiting" ? (
        <GrowMyApproval projectId={projectId} turn={turn} />
      ) : turn.status === "failed" ? (
        <Bubble from="rifza">
          <span className="text-destructive">{turn.error}</span>
        </Bubble>
      ) : (
        <Bubble from="rifza">
          <span className="text-muted-foreground">Still answering…</span>
        </Bubble>
      )}
    </li>
  );
}

export function Bubble({
  from,
  children,
}: {
  from: "you" | "rifza";
  children: React.ReactNode;
}) {
  return (
    <div className={from === "you" ? "flex justify-end" : "flex justify-start"}>
      <div
        className={
          from === "you"
            ? "max-w-[85%] rounded-2xl rounded-br-sm bg-primary px-4 py-2 text-sm whitespace-pre-wrap text-primary-foreground"
            : "max-w-[85%] rounded-2xl rounded-bl-sm bg-muted px-4 py-2 text-sm"
        }
      >
        <span className="sr-only">{from === "you" ? "You: " : "GrowMy: "}</span>
        {children}
      </div>
    </div>
  );
}
