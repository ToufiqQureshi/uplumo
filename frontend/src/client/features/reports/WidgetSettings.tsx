import { useId, useState } from "react";
import { Plus, X } from "lucide-react";
import { cn } from "cn";
import { Button } from "@/client/components/ui/button";
import { Input } from "@/client/components/ui/input";
import { Textarea } from "@/client/components/ui/textarea";
import type { ReportOptions } from "./reportBuilderApi";
import { MAX_ITEMS, type Widget } from "./reportLayout";
import { ShapeArt } from "./ShapeArt";
import { catalogEntry, type ItemKind } from "./widgetCatalog";

const LIMITS = [5, 10, 20, 50];

function Chip({
  on,
  onClick,
  children,
}: {
  on: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={cn(
        "h-8 rounded-full border px-3 text-xs font-medium transition-colors",
        on
          ? "border-foreground bg-foreground text-background"
          : "border-border bg-background text-foreground hover:bg-muted",
      )}
    >
      {children}
    </button>
  );
}

function Field({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="space-y-1.5">
      <p className="text-xs font-medium text-muted-foreground">{label}</p>
      {children}
    </div>
  );
}

function itemSuggestions(kind: ItemKind, options: ReportOptions | undefined) {
  return options?.[kind] ?? [];
}

function ItemsEditor({
  kind,
  label,
  hint,
  items,
  options,
  onChange,
}: {
  kind: ItemKind;
  label: string;
  hint: string;
  items: string[];
  options: ReportOptions | undefined;
  onChange: (items: string[]) => void;
}) {
  const [draft, setDraft] = useState("");
  const listId = useId();
  const suggestions = itemSuggestions(kind, options).filter(
    (item) => !items.includes(item),
  );
  const full = items.length >= MAX_ITEMS;
  const add = (value: string) => {
    const item = value.trim();
    if (!item || items.includes(item) || full) return;
    onChange([...items, item]);
    setDraft("");
  };
  return (
    <Field label={`${label} (${items.length}/${MAX_ITEMS})`}>
      {items.length > 0 ? (
        <ul className="flex flex-wrap gap-1.5">
          {items.map((item) => (
            <li
              key={item}
              className="inline-flex max-w-full items-center gap-1 rounded-full bg-muted py-1 pl-3 pr-1 text-xs"
            >
              <span className="truncate">{item}</span>
              <button
                type="button"
                aria-label={`Remove ${item}`}
                onClick={() => onChange(items.filter((x) => x !== item))}
                className="grid size-5 place-items-center rounded-full hover:bg-background"
              >
                <X className="size-3" />
              </button>
            </li>
          ))}
        </ul>
      ) : null}
      <div className="flex gap-2">
        <Input
          value={draft}
          list={listId}
          placeholder={hint}
          disabled={full}
          aria-label={`Add ${label.toLowerCase()}`}
          className="h-9"
          maxLength={300}
          onChange={(event) => setDraft(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Enter") {
              event.preventDefault();
              add(draft);
            }
          }}
        />
        <datalist id={listId}>
          {suggestions.slice(0, 100).map((item) => (
            <option key={item} value={item} />
          ))}
        </datalist>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="h-9"
          disabled={full || !draft.trim()}
          onClick={() => add(draft)}
        >
          <Plus data-icon="inline-start" />
          Add
        </Button>
      </div>
      {suggestions.length > 0 && !full ? (
        <div className="flex flex-wrap gap-1.5">
          {suggestions.slice(0, 6).map((item) => (
            <button
              key={item}
              type="button"
              onClick={() => add(item)}
              className="max-w-full truncate rounded-full border border-dashed px-2.5 py-1 text-xs text-muted-foreground hover:border-foreground hover:text-foreground"
            >
              + {item}
            </button>
          ))}
        </div>
      ) : null}
    </Field>
  );
}

/** Every choice one widget offers. Used when adding a widget and when it is
 *  selected in the builder. */
export function WidgetSettings({
  widget,
  options,
  onChange,
}: {
  widget: Widget;
  options: ReportOptions | undefined;
  onChange: (widget: Widget) => void;
}) {
  const entry = catalogEntry(widget.type);
  const o = widget.options;
  const set = (patch: Partial<Widget["options"]>) =>
    onChange({ ...widget, options: { ...o, ...patch } });
  const metrics = o.metrics ?? [];
  return (
    <div className="space-y-5">
      {entry.text === "long" ? (
        <Field label="Text">
          <Textarea
            value={o.text ?? ""}
            rows={6}
            maxLength={4000}
            aria-label="Text"
            onChange={(event) => set({ text: event.target.value })}
          />
        </Field>
      ) : entry.text === "line" ? (
        <Field label="Heading">
          <Input
            value={o.text ?? ""}
            maxLength={4000}
            aria-label="Heading"
            onChange={(event) => set({ text: event.target.value })}
          />
        </Field>
      ) : (
        <Field label="Title">
          <Input
            value={widget.title ?? ""}
            placeholder={entry.label}
            maxLength={80}
            aria-label="Widget title"
            onChange={(event) =>
              onChange({ ...widget, title: event.target.value })
            }
          />
        </Field>
      )}
      {entry.metrics ? (
        <Field label="Metrics">
          <div className="flex flex-wrap gap-1.5">
            {entry.metrics.map((m) => {
              const on = metrics.includes(m.value);
              return (
                <Chip
                  key={m.value}
                  on={on}
                  onClick={() => {
                    const next = on
                      ? metrics.filter((x) => x !== m.value)
                      : entry
                          .metrics!.map((x) => x.value)
                          .filter((x) => x === m.value || metrics.includes(x));
                    if (next.length > 0) set({ metrics: next });
                  }}
                >
                  {m.label}
                </Chip>
              );
            })}
          </div>
        </Field>
      ) : null}
      {entry.items ? (
        <ItemsEditor
          {...entry.items}
          items={o.items ?? []}
          options={options}
          onChange={(items) => set({ items })}
        />
      ) : null}
      <div className="flex flex-wrap gap-5">
        {entry.views ? (
          <Field label="Show as">
            <div className="flex gap-1.5">
              {entry.views.map((v) => (
                <button
                  key={v.value}
                  type="button"
                  aria-pressed={o.view === v.value}
                  onClick={() => set({ view: v.value })}
                  className={cn(
                    "flex w-16 flex-col items-center gap-1 rounded-lg border px-1.5 pb-1.5 pt-2 text-xs font-medium transition-colors hover:border-foreground/40",
                    o.view === v.value
                      ? "border-foreground bg-muted text-foreground"
                      : "text-muted-foreground",
                  )}
                >
                  <ShapeArt shape={v.label} className="h-5 w-8" />
                  {v.label}
                </button>
              ))}
            </div>
          </Field>
        ) : null}
        {entry.limit ? (
          <Field label="Rows">
            <div className="flex gap-1.5">
              {LIMITS.map((n) => (
                <Chip
                  key={n}
                  on={(o.limit ?? 10) === n}
                  onClick={() => set({ limit: n })}
                >
                  {n}
                </Chip>
              ))}
            </div>
          </Field>
        ) : null}
        {widget.type !== "heading" ? (
          <Field label="Width">
            <div className="flex gap-1.5">
              <Chip
                on={widget.width === "half"}
                onClick={() => onChange({ ...widget, width: "half" })}
              >
                Half
              </Chip>
              <Chip
                on={widget.width !== "half"}
                onClick={() => onChange({ ...widget, width: "full" })}
              >
                Full
              </Chip>
            </div>
          </Field>
        ) : null}
      </div>
    </div>
  );
}
