import { useId } from "react";
import { Plus, Trash2, X } from "lucide-react";
import { Button } from "@/client/components/ui/button";
import { Input } from "@/client/components/ui/input";
import {
  GOAL_METRICS,
  MAX_GOALS,
  type ChartNote,
  type Goal,
  type Widget,
} from "./reportLayout";

/** Goals widget: each row picks a number and its target for the period. */
export function GoalsEditor({
  widget,
  onChange,
}: {
  widget: Widget;
  onChange: (widget: Widget) => void;
}) {
  const goals = widget.options.goals ?? [];
  const set = (next: Goal[]) =>
    onChange({ ...widget, options: { ...widget.options, goals: next } });
  const unused = GOAL_METRICS.filter(
    (m) => !goals.some((g) => g.metric === m.value),
  );
  return (
    <section className="space-y-2">
      <h3 className="text-xs font-medium text-muted-foreground">Goals</h3>
      {goals.length === 0 ? (
        <p className="text-xs text-muted-foreground">
          Add a goal, such as the clicks from Google you aim for this period.
        </p>
      ) : null}
      {goals.map((goal, i) => (
        <div key={goal.metric} className="flex items-center gap-2">
          <select
            aria-label={`Goal ${i + 1} number`}
            value={goal.metric}
            className="h-9 min-w-0 flex-1 rounded-lg border border-input bg-background px-2 text-sm"
            onChange={(event) =>
              set(
                goals.map((g, j) =>
                  j === i ? { ...g, metric: event.target.value } : g,
                ),
              )
            }
          >
            {GOAL_METRICS.filter(
              (m) =>
                m.value === goal.metric ||
                !goals.some((g) => g.metric === m.value),
            ).map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
          <Input
            type="number"
            min={1}
            inputMode="numeric"
            aria-label={`Goal ${i + 1} target`}
            value={goal.target > 0 ? String(goal.target) : ""}
            placeholder="Target"
            className="h-9 w-28"
            onChange={(event) =>
              set(
                goals.map((g, j) =>
                  j === i ? { ...g, target: Number(event.target.value) } : g,
                ),
              )
            }
          />
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={`Remove goal ${i + 1}`}
            onClick={() => set(goals.filter((_, j) => j !== i))}
          >
            <Trash2 />
          </Button>
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        size="sm"
        disabled={goals.length >= MAX_GOALS || unused.length === 0}
        onClick={() => set([...goals, { metric: unused[0].value, target: 0 }])}
      >
        <Plus data-icon="inline-start" />
        Add goal
      </Button>
    </section>
  );
}

/** Dated notes drawn on every daily chart, such as the day the site moved. */
export function ChartNotesPanel({
  notes,
  onChange,
  onClose,
}: {
  notes: ChartNote[];
  onChange: (notes: ChartNote[]) => void;
  onClose: () => void;
}) {
  const id = useId();
  const update = (i: number, patch: Partial<ChartNote>) =>
    onChange(notes.map((n, j) => (j === i ? { ...n, ...patch } : n)));
  return (
    <div className="space-y-4">
      <div className="flex items-start justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold">Chart notes</h2>
          <p className="text-xs text-muted-foreground">
            A numbered pin on that day in every daily chart, with the note
            listed under the chart. Explain spikes and drops, launches or a site
            move.
          </p>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Close chart notes"
          onClick={onClose}
        >
          <X />
        </Button>
      </div>
      {notes.map((note, i) => (
        <div key={i} className="space-y-1.5 rounded-lg border p-2">
          <div className="flex items-center gap-2">
            <Input
              id={`${id}-${i}`}
              type="date"
              aria-label={`Note ${i + 1} date`}
              value={note.date}
              className="h-8 flex-1"
              onChange={(event) => update(i, { date: event.target.value })}
            />
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={`Remove note ${i + 1}`}
              onClick={() => onChange(notes.filter((_, j) => j !== i))}
            >
              <Trash2 />
            </Button>
          </div>
          <Input
            aria-label={`Note ${i + 1} text`}
            value={note.text}
            placeholder="What happened that day"
            className="h-8"
            onChange={(event) => update(i, { text: event.target.value })}
          />
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() => onChange([...notes, { date: "", text: "" }])}
      >
        <Plus data-icon="inline-start" />
        Add note
      </Button>
    </div>
  );
}
