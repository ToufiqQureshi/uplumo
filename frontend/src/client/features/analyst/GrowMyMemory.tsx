import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Pencil, Trash2 } from "lucide-react";
import { Badge } from "@/client/components/ui/badge";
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
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import {
  addFact,
  deleteFact,
  getMemory,
  MAX_FACT,
  memoryKey,
  TOPIC_LABELS,
  updateFact,
  type Fact,
  type Memory,
  type Topic,
} from "./growmyMemoryApi";

const TOPIC_ITEMS = Object.entries(TOPIC_LABELS).map(([value, label]) => ({
  value,
  label,
}));

function isTopic(value: string): value is Topic {
  return value in TOPIC_LABELS;
}

/**
 * What GrowMy knows about the business. GrowMy asks its open questions one
 * at a time; answers, facts GrowMy saved from the chat and facts the owner
 * adds are listed here to edit or delete. Nothing here spends credits.
 */
export function GrowMyMemory({ projectId }: { projectId: string }) {
  const client = useQueryClient();
  const memory = useQuery({
    queryKey: memoryKey(projectId),
    queryFn: () => getMemory(projectId),
    retry: false,
  });
  const save = (next: Memory) =>
    client.setQueryData(memoryKey(projectId), next);
  const add = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: (input: { topic: Topic; fact: string }) =>
      addFact(projectId, input),
    onSuccess: (next) => {
      save(next);
      setDeleted(null);
    },
  });
  const update = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: (input: { id: string; fact: string }) =>
      updateFact(projectId, input),
    onSuccess: save,
  });
  const remove = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: (fact: Fact) => deleteFact(projectId, fact.id),
    onSuccess: (next, fact) => {
      save(next);
      setDeleted(fact);
    },
  });
  const [later, setLater] = useState<Topic[]>([]);
  // The last fact deleted, until it is restored or anything is added.
  const [deleted, setDeleted] = useState<Fact | null>(null);

  if (memory.isError) {
    return (
      <p role="alert" className="text-sm text-destructive">
        {getStandardErrorMessage(memory.error)}
      </p>
    );
  }
  const data = memory.data;
  if (!data) return null;
  // Facts from the Context page do not count toward GrowMy's own limit.
  const saved = data.facts.filter((f) => f.source !== "context").length;
  const full = saved >= data.max;
  const open = data.questions.filter((q) => !later.includes(q.topic));
  const question = open[0];
  const failed = add.error ?? update.error ?? remove.error;

  return (
    <Card>
      <CardHeader>
        <CardTitle>What GrowMy knows</CardTitle>
        <CardDescription>
          GrowMy reads this before every answer. Edit or delete anything that is
          wrong. {saved} of {data.max}.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {question && !full ? (
          <AnswerForm
            key={question.topic}
            label={question.question}
            placeholder={question.placeholder}
            left={open.length}
            pending={add.isPending}
            onSave={(fact) => add.mutate({ topic: question.topic, fact })}
            onLater={() => setLater([...later, question.topic])}
          />
        ) : null}
        {data.facts.length > 0 ? (
          <ul className="divide-y rounded-md border">
            {data.facts.map((f) => (
              <FactRow
                key={f.id}
                projectId={projectId}
                fact={f}
                busy={update.isPending || remove.isPending}
                onSave={(fact) => update.mutateAsync({ id: f.id, fact })}
                onDelete={() => remove.mutate(f)}
              />
            ))}
          </ul>
        ) : null}
        {deleted ? (
          <p
            role="status"
            className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground"
          >
            <span className="min-w-0 flex-1 break-words">
              Deleted: {deleted.fact}
            </span>
            <Button
              size="sm"
              variant="outline"
              disabled={add.isPending}
              onClick={() => {
                // Hidden at once so a second click cannot save it twice;
                // shown again if saving fails.
                setDeleted(null);
                add.mutate(
                  { topic: deleted.topic, fact: deleted.fact },
                  { onError: () => setDeleted(deleted) },
                );
              }}
            >
              Undo
            </Button>
          </p>
        ) : null}
        {full ? (
          <p className="text-sm text-muted-foreground">
            GrowMy remembers up to {data.max} things. Delete one to add more.
          </p>
        ) : (
          <AddForm
            pending={add.isPending}
            onAdd={(topic, fact) => add.mutateAsync({ topic, fact })}
          />
        )}
        {failed ? (
          <p role="alert" className="text-sm text-destructive">
            {getStandardErrorMessage(failed)}
          </p>
        ) : null}
      </CardContent>
    </Card>
  );
}

function AnswerForm(props: {
  label: string;
  placeholder: string;
  left: number;
  pending: boolean;
  onSave: (fact: string) => void;
  onLater: () => void;
}) {
  const [value, setValue] = useState("");
  return (
    <form
      className="space-y-2 rounded-md bg-muted/50 p-3"
      onSubmit={(event) => {
        event.preventDefault();
        if (value.trim()) props.onSave(value.trim());
      }}
    >
      <label htmlFor="growmy-question" className="block text-sm font-medium">
        GrowMy asks: {props.label}
        <span className="ml-2 font-normal text-muted-foreground">
          {props.left} {props.left === 1 ? "question" : "questions"} left
        </span>
      </label>
      <div className="flex flex-wrap gap-2">
        <Input
          id="growmy-question"
          className="min-w-0 flex-1"
          value={value}
          maxLength={MAX_FACT}
          placeholder={props.placeholder}
          onChange={(event) => setValue(event.target.value)}
        />
        <Button type="submit" disabled={!value.trim() || props.pending}>
          Save
        </Button>
        <Button type="button" variant="ghost" onClick={props.onLater}>
          Later
        </Button>
      </div>
    </form>
  );
}

function FactRow(props: {
  projectId: string;
  fact: Fact;
  busy: boolean;
  onSave: (fact: string) => Promise<unknown>;
  onDelete: () => void;
}) {
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(props.fact.fact);
  const cancel = () => {
    setValue(props.fact.fact);
    setEditing(false);
  };
  if (props.fact.source === "context") {
    // One business, one memory: this line lives on the Context page.
    return (
      <li className="flex flex-wrap items-center gap-2 p-3 text-sm">
        <Badge variant="outline">{TOPIC_LABELS[props.fact.topic]}</Badge>
        <span className="min-w-0 flex-1 break-words">{props.fact.fact}</span>
        <Link
          to="/p/$projectId/context"
          params={{ projectId: props.projectId }}
          className="text-xs text-muted-foreground underline underline-offset-2"
        >
          Edit on the Context page
        </Link>
      </li>
    );
  }
  return (
    <li className="flex flex-wrap items-center gap-2 p-3 text-sm">
      <Badge variant="outline">{TOPIC_LABELS[props.fact.topic]}</Badge>
      {editing ? (
        <form
          className="flex min-w-0 flex-1 gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            if (!value.trim()) return;
            props.onSave(value.trim()).then(
              () => setEditing(false),
              () => undefined,
            );
          }}
        >
          <Input
            aria-label="Edit fact"
            className="min-w-0 flex-1"
            value={value}
            maxLength={MAX_FACT}
            onChange={(event) => setValue(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Escape") cancel();
            }}
          />
          <Button type="submit" size="sm" disabled={!value.trim()}>
            Save
          </Button>
          <Button type="button" size="sm" variant="ghost" onClick={cancel}>
            Cancel
          </Button>
        </form>
      ) : (
        <span className="min-w-0 flex-1 break-words">
          {props.fact.fact}
          {props.fact.source === "growmy" ? (
            <span className="ml-2 text-xs text-muted-foreground">
              saved from the chat
            </span>
          ) : null}
        </span>
      )}
      {editing ? null : (
        <Button
          variant="ghost"
          size="icon"
          aria-label={`Edit: ${props.fact.fact}`}
          disabled={props.busy}
          onClick={() => setEditing(true)}
        >
          <Pencil className="size-4" aria-hidden />
        </Button>
      )}
      <Button
        variant="ghost"
        size="icon"
        aria-label={`Delete: ${props.fact.fact}`}
        disabled={props.busy}
        onClick={props.onDelete}
      >
        <Trash2 className="size-4" aria-hidden />
      </Button>
    </li>
  );
}

function AddForm(props: {
  pending: boolean;
  onAdd: (topic: Topic, fact: string) => Promise<unknown>;
}) {
  const [topic, setTopic] = useState<Topic>("other");
  const [value, setValue] = useState("");
  return (
    <form
      className="flex flex-wrap gap-2"
      onSubmit={(event) => {
        event.preventDefault();
        if (!value.trim()) return;
        // Cleared only once saved, so a refused fact can be corrected.
        props.onAdd(topic, value.trim()).then(
          () => setValue(""),
          () => undefined,
        );
      }}
    >
      <Select
        items={TOPIC_ITEMS}
        value={topic}
        onValueChange={(next) => {
          if (next !== null && isTopic(next)) setTopic(next);
        }}
      >
        <SelectTrigger className="w-40" aria-label="About">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {TOPIC_ITEMS.map((item) => (
            <SelectItem key={item.value} value={item.value}>
              {item.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Input
        aria-label="Something GrowMy should know"
        className="min-w-0 flex-1"
        value={value}
        maxLength={MAX_FACT}
        placeholder="Something GrowMy should know"
        onChange={(event) => setValue(event.target.value)}
      />
      <Button
        type="submit"
        variant="outline"
        disabled={!value.trim() || props.pending}
      >
        Add
      </Button>
    </form>
  );
}
