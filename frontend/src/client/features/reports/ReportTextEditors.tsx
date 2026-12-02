import { useId } from "react";
import { Plus, RotateCcw, Trash2 } from "lucide-react";
import { cn } from "cn";
import { Button } from "@/client/components/ui/button";
import { Input } from "@/client/components/ui/input";
import { Textarea } from "@/client/components/ui/textarea";
import {
  LINE_TONES,
  type EditedGroup,
  type EditedLine,
  type LineTone,
  type LayoutPage,
  type Widget,
} from "./reportLayout";

const TONES: Record<LineTone, { mark: string; label: string }> = {
  up: { mark: "↑", label: "Went up" },
  down: { mark: "↓", label: "Went down" },
  flat: { mark: "•", label: "Neutral" },
  warn: { mark: "!", label: "Needs attention" },
};

/** The author's comment under any widget, shown to the client. */
export function WidgetComment({
  widget,
  onChange,
}: {
  widget: Widget;
  onChange: (widget: Widget) => void;
}) {
  const id = useId();
  return (
    <section className="space-y-2">
      <label htmlFor={id} className="text-xs font-medium text-muted-foreground">
        Comment for the client
      </label>
      <Textarea
        id={id}
        aria-label="Comment for the client"
        value={widget.options.note ?? ""}
        placeholder="Explain what happened, e.g. the drop on 12 Nov came from the site move."
        onChange={(event) =>
          onChange({
            ...widget,
            options: { ...widget.options, note: event.target.value },
          })
        }
      />
      <p className="text-xs text-muted-foreground">
        Shown under this widget. Leave a blank line between paragraphs.
      </p>
    </section>
  );
}

function setLines(widget: Widget, lines: EditedGroup[]): Widget {
  return { ...widget, options: { ...widget.options, edited: true, lines } };
}

/** Summary and wins: start from the words the report writes, then rewrite,
 *  remove or add lines. */
export function EditableLines({
  widget,
  auto,
  onChange,
}: {
  widget: Widget;
  /** The lines the report writes from the numbers; undefined while the
   *  preview is loading. */
  auto: EditedGroup[] | undefined;
  onChange: (widget: Widget) => void;
}) {
  if (!widget.options.edited) {
    return (
      <section className="space-y-2">
        <h3 className="text-xs font-medium text-muted-foreground">Words</h3>
        <p className="text-xs text-muted-foreground">
          These lines are written from the numbers. Edit them to use your own
          words, remove a line or add one.
        </p>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={!auto}
          onClick={() => auto && onChange(setLines(widget, auto))}
        >
          Edit the words
        </Button>
      </section>
    );
  }
  const groups = widget.options.lines ?? [];
  const update = (next: EditedGroup[]) => onChange(setLines(widget, next));
  const updateGroup = (index: number, group: EditedGroup) =>
    update(groups.map((g, i) => (i === index ? group : g)));
  return (
    <section className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-xs font-medium text-muted-foreground">
          Your words
        </h3>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() =>
            onChange({
              ...widget,
              options: { ...widget.options, edited: false, lines: undefined },
            })
          }
        >
          <RotateCcw data-icon="inline-start" />
          Use the numbers' words
        </Button>
      </div>
      {groups.length === 0 ? (
        <p className="text-xs text-muted-foreground">
          No lines: this block is left out of the report.
        </p>
      ) : null}
      {groups.map((group, gi) => (
        <div key={gi} className="space-y-2 rounded-lg border p-2">
          <Input
            value={group.title}
            aria-label={`Heading ${gi + 1}`}
            placeholder="Heading (optional)"
            className="h-8 text-xs font-semibold uppercase tracking-wide"
            onChange={(event) =>
              updateGroup(gi, { ...group, title: event.target.value })
            }
          />
          {group.lines.map((line, li) => (
            <LineEditor
              key={li}
              line={line}
              label={`Line ${li + 1} under heading ${gi + 1}`}
              onChange={(next) =>
                updateGroup(gi, {
                  ...group,
                  lines: group.lines.map((l, i) => (i === li ? next : l)),
                })
              }
              onRemove={() =>
                updateGroup(gi, {
                  ...group,
                  lines: group.lines.filter((_, i) => i !== li),
                })
              }
            />
          ))}
          <div className="flex flex-wrap gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() =>
                updateGroup(gi, {
                  ...group,
                  lines: [...group.lines, { tone: "flat", title: "" }],
                })
              }
            >
              <Plus data-icon="inline-start" />
              Add line
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="text-destructive"
              onClick={() => update(groups.filter((_, i) => i !== gi))}
            >
              <Trash2 data-icon="inline-start" />
              Remove heading
            </Button>
          </div>
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() =>
          update([
            ...groups,
            { title: "", lines: [{ tone: "flat", title: "" }] },
          ])
        }
      >
        <Plus data-icon="inline-start" />
        Add heading
      </Button>
    </section>
  );
}

function LineEditor({
  line,
  label,
  onChange,
  onRemove,
}: {
  line: EditedLine;
  label: string;
  onChange: (line: EditedLine) => void;
  onRemove: () => void;
}) {
  return (
    <div className="space-y-1.5 rounded-md bg-muted/40 p-2">
      <div className="flex items-center gap-1">
        <div role="group" aria-label={`${label} tone`} className="flex gap-1">
          {LINE_TONES.map((tone) => (
            <button
              key={tone}
              type="button"
              title={TONES[tone].label}
              aria-label={TONES[tone].label}
              aria-pressed={line.tone === tone}
              onClick={() => onChange({ ...line, tone })}
              className={cn(
                "grid size-7 place-items-center rounded-md border text-xs font-semibold",
                line.tone === tone
                  ? "border-foreground bg-foreground text-background"
                  : "bg-background hover:bg-muted",
              )}
            >
              {TONES[tone].mark}
            </button>
          ))}
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          className="ml-auto"
          aria-label={`Remove ${label.toLowerCase()}`}
          onClick={onRemove}
        >
          <Trash2 />
        </Button>
      </div>
      <Input
        value={line.title}
        aria-label={label}
        placeholder="What happened"
        className="h-8 text-sm font-medium"
        onChange={(event) => onChange({ ...line, title: event.target.value })}
      />
      <Textarea
        value={line.detail ?? ""}
        aria-label={`${label} detail`}
        placeholder="Detail (optional)"
        className="min-h-10 text-xs"
        onChange={(event) => onChange({ ...line, detail: event.target.value })}
      />
    </div>
  );
}

/** The sentence under a page title: the report's, the author's, or none. */
export function PageIntroEditor({
  page,
  auto,
  onChange,
}: {
  page: LayoutPage;
  /** The sentence the report writes from the numbers, or "" when none. */
  auto: string | undefined;
  onChange: (intro: string | undefined) => void;
}) {
  const id = useId();
  const own = page.intro !== undefined;
  return (
    <details className="mb-2 rounded-lg border bg-background px-3 py-2 text-sm">
      <summary className="cursor-pointer text-xs font-medium text-muted-foreground">
        Sentence under “{page.title}”
        {own ? (page.intro ? " · your words" : " · hidden") : ""}
      </summary>
      <div className="mt-2 space-y-2">
        <label htmlFor={id} className="sr-only">
          Sentence under {page.title}
        </label>
        <Textarea
          id={id}
          aria-label={`Sentence under ${page.title}`}
          value={own ? page.intro : (auto ?? "")}
          placeholder="Hidden. Write a sentence to show one."
          onChange={(event) => onChange(event.target.value)}
        />
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={!own}
            onClick={() => onChange(undefined)}
          >
            <RotateCcw data-icon="inline-start" />
            Use the numbers' sentence
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={own && page.intro === ""}
            onClick={() => onChange("")}
          >
            Hide it
          </Button>
        </div>
      </div>
    </details>
  );
}
