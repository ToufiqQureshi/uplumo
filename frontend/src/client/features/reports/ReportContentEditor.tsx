import { useEffect, useRef, useState, type FormEvent } from "react";
import { Search, X } from "lucide-react";
import { Button } from "@/client/components/ui/button";
import { Input } from "@/client/components/ui/input";
import { Textarea } from "@/client/components/ui/textarea";
import type { ContentEdits, ReportContent } from "./reportBuilderApi";
import type { LayoutPage } from "./reportLayout";
import { catalogEntry } from "./widgetCatalog";

const PAGE_SIZE = 30;
const MAX_EDITS = 1000;
const MAX_CHARS = 4000;
const MAX_BYTES = 128 * 1024;
type Field = ReportContent["fields"][number];
type Linked = { fieldId: string; from: string; to: string; items: Match[] };
type Match = { field: Field; value: string };

const setEdit = (next: ContentEdits, field: Field, value: string) => {
  if (value === field.value) delete next[field.id];
  else next[field.id] = value;
};

const escapeRegExp = (text: string) =>
  text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

/**
 * Other fields in the report that still show `oldValue` after a field changed
 * from it to `newValue`, with the text they would have once changed. Only whole
 * tokens match, so 372 never matches inside 1372, 372.5 or 3,372, but does
 * before sentence punctuation ("372."). Chart numbers change only to a valid number.
 */
export function linkedEdits(
  fields: Field[],
  edits: ContentEdits,
  changedId: string,
  oldValue: string,
  newValue: string,
): Match[] {
  const from = oldValue.trim();
  if (!from || oldValue === newValue) return [];
  const token = new RegExp(
    `(?<![\\p{L}\\p{N}]|\\p{N}[.,])${escapeRegExp(from)}(?![\\p{L}\\p{N}]|[.,]\\p{N})`,
    "gu",
  );
  const n = newValue.trim() === "" ? Number.NaN : Number(newValue);
  const matches: Match[] = [];
  for (const field of fields) {
    if (field.id === changedId || field.kind === "url") continue;
    const current = edits[field.id] ?? field.value;
    const value =
      field.kind === "number"
        ? current.trim() === from && n >= 0 && n <= (field.max ?? Infinity)
          ? newValue
          : current
        : current.replace(token, () => newValue);
    if (value !== current && value.length <= MAX_CHARS)
      matches.push({ field, value });
  }
  return matches;
}

export function ReportContentEditor({
  content,
  loading,
  coverOnly,
  page,
  widgetId,
  edits,
  onChange,
  onScopeChange,
  onClose,
}: {
  content?: ReportContent;
  loading: boolean;
  coverOnly: boolean;
  page: LayoutPage;
  widgetId: string | null;
  edits: ContentEdits;
  onChange: (edits: ContentEdits) => void;
  onScopeChange: (cover: boolean) => void;
  onClose: () => void;
}) {
  const [widgetScope, setWidgetScope] = useState(widgetId ?? ":page");
  const scope = coverOnly ? ":report" : widgetScope;
  const [search, setSearch] = useState("");
  const [visible, setVisible] = useState(PAGE_SIZE);
  const [fieldId, setFieldId] = useState<string>();
  const [linked, setLinked] = useState<Linked>();
  const [linkedError, setLinkedError] = useState<string>();
  const query = search.trim().toLocaleLowerCase();
  const filtered = (content?.fields ?? []).filter((field) => {
    const inScope =
      scope === ":report"
        ? !field.pageId
        : scope === ":page"
          ? field.pageId === page.id
          : field.widgetId === scope;
    return (
      inScope &&
      (!query ||
        `${field.label} ${field.value} ${edits[field.id] ?? ""}`
          .toLocaleLowerCase()
          .includes(query))
    );
  });
  const selected = filtered.find((field) => field.id === fieldId);
  const missing = content?.missing ?? [];

  const commit = (next: ContentEdits) => {
    const entries = Object.entries(next);
    const bytes = entries.reduce(
      (total, [key, text]) =>
        total + key.length + new TextEncoder().encode(text).length,
      0,
    );
    if (entries.length > MAX_EDITS || bytes > MAX_BYTES) {
      return "This report has reached its content edit limit. Shorten or restore some edits.";
    }
    onChange(next);
  };

  const change = (field: Field, value: string) => {
    const next = { ...edits };
    setEdit(next, field, value);
    const error = commit(next);
    if (error) return error;
    const items = linkedEdits(
      content?.fields ?? [],
      edits,
      field.id,
      edits[field.id] ?? field.value,
      value,
    );
    setLinkedError(undefined);
    setLinked(
      items.length
        ? {
            fieldId: field.id,
            from: (edits[field.id] ?? field.value).trim(),
            to: value,
            items,
          }
        : undefined,
    );
  };

  const changeAll = (match: Linked) => {
    const next = { ...edits };
    for (const item of match.items) setEdit(next, item.field, item.value);
    const error = commit(next);
    setLinkedError(error);
    if (!error) setLinked(undefined);
  };

  return (
    <section className="space-y-4" aria-label="Report content editor">
      <div className="flex items-start justify-between gap-2">
        <div>
          <h2 className="text-base font-semibold">Edit report content</h2>
          <p className="mt-1 text-xs text-muted-foreground">
            Choose a field to change it in this report.
          </p>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Close content editor"
          onClick={onClose}
        >
          <X />
        </Button>
      </div>

      <label className="grid gap-1.5 text-sm font-medium">
        Show fields from
        <select
          className="h-9 w-full rounded-lg border bg-background px-2 text-sm font-normal"
          value={scope}
          onChange={(event) => {
            if (event.target.value !== ":report")
              setWidgetScope(event.target.value);
            onScopeChange(event.target.value === ":report");
            setFieldId(undefined);
            setLinked(undefined);
            setVisible(PAGE_SIZE);
          }}
        >
          <option value=":page">{page.title} · Entire page</option>
          <option value=":report">Cover and footer</option>
          {page.widgets.map((widget) => (
            <option key={widget.id} value={widget.id}>
              {widget.title || catalogEntry(widget.type).label}
            </option>
          ))}
        </select>
      </label>

      {!loading && missing.length > 0 ? (
        <div className="space-y-2 rounded-lg border bg-muted/40 p-3 text-sm">
          <p>{missing.length} edits no longer match this layout or its data.</p>
          <ul className="space-y-1">
            {missing.map((id) => (
              <li key={id} className="flex items-center justify-between gap-2">
                <span className="truncate text-muted-foreground">
                  {edits[id] || "Cleared field"}
                </span>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    const next = { ...edits };
                    delete next[id];
                    onChange(next);
                  }}
                >
                  Discard edit
                </Button>
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {selected ? (
        <FieldEditor
          key={`${selected.id}/${edits[selected.id] ?? ""}`}
          field={selected}
          current={edits[selected.id] ?? selected.value}
          edited={Object.hasOwn(edits, selected.id)}
          onSave={(value) => change(selected, value)}
        />
      ) : null}

      {linked && selected?.id === linked.fieldId ? (
        <div className="space-y-2 rounded-lg border bg-muted/40 p-3 text-sm">
          <p>
            “{linked.from}” also appears in {linked.items.length} other{" "}
            {linked.items.length === 1 ? "place" : "places"} in this report.
          </p>
          <ul className="space-y-1 text-xs text-muted-foreground">
            {linked.items.slice(0, 5).map(({ field }) => (
              <li key={field.id} className="truncate">
                {field.label}: {edits[field.id] ?? field.value}
              </li>
            ))}
            {linked.items.length > 5 ? (
              <li>+ {linked.items.length - 5} more</li>
            ) : null}
          </ul>
          {linkedError ? (
            <p role="alert" className="text-xs text-destructive">
              {linkedError}
            </p>
          ) : null}
          <div className="flex flex-wrap gap-2">
            <Button size="sm" type="button" onClick={() => changeAll(linked)}>
              Change all to “{linked.to}”
            </Button>
            <Button
              size="sm"
              variant="ghost"
              type="button"
              onClick={() => setLinked(undefined)}
            >
              Keep them
            </Button>
          </div>
        </div>
      ) : null}

      <div className="relative">
        <Search className="pointer-events-none absolute top-2.5 left-2.5 size-4 text-muted-foreground" />
        <Input
          className="pl-9"
          aria-label="Find report content"
          placeholder="Find a label, sentence or value"
          value={search}
          onChange={(event) => {
            setSearch(event.target.value);
            setVisible(PAGE_SIZE);
          }}
        />
      </div>
      {filtered.length ? (
        <ul className="divide-y overflow-hidden rounded-lg border">
          {filtered.slice(0, visible).map((field) => (
            <li key={field.id}>
              <button
                type="button"
                className="grid w-full gap-0.5 px-3 py-2.5 text-left text-sm hover:bg-muted aria-pressed:bg-muted"
                aria-pressed={field.id === fieldId}
                onClick={() => {
                  setFieldId(field.id);
                  setLinked(undefined);
                }}
              >
                <span className="text-xs font-medium text-muted-foreground">
                  {field.label}
                  {Object.hasOwn(edits, field.id) ? " · Edited" : ""}
                </span>
                <span className="line-clamp-2 break-words">
                  {edits[field.id] ?? field.value}
                </span>
              </button>
            </li>
          ))}
        </ul>
      ) : (
        <p role="status" className="text-sm text-muted-foreground">
          {loading ? "Loading report content…" : "No matching fields."}
        </p>
      )}
      {filtered.length > visible ? (
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={() => setVisible(visible + PAGE_SIZE)}
        >
          Show more fields
        </Button>
      ) : null}
    </section>
  );
}

function FieldEditor({
  field,
  current,
  edited,
  onSave,
}: {
  field: Field;
  current: string;
  edited: boolean;
  onSave: (value: string) => string | undefined;
}) {
  const [value, setValue] = useState(current);
  const [error, setError] = useState<string>();
  const editor = useRef<HTMLFormElement>(null);
  useEffect(() => {
    editor.current?.querySelector<HTMLElement>("input, textarea")?.focus();
  }, []);
  const save = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setError(onSave(value));
  };
  return (
    <form
      ref={editor}
      onSubmit={save}
      className="space-y-2 rounded-lg border bg-muted/30 p-3"
    >
      <p className="text-xs font-medium text-muted-foreground">{field.label}</p>
      {field.kind === "text" ? (
        <Textarea
          aria-label="Report field value"
          rows={4}
          maxLength={MAX_CHARS}
          value={value}
          onChange={(event) => setValue(event.target.value)}
        />
      ) : (
        <Input
          aria-label="Report field value"
          type={field.kind}
          min={field.kind === "number" ? 0 : undefined}
          max={field.max}
          step={field.kind === "number" ? "any" : undefined}
          required={field.kind === "number"}
          maxLength={MAX_CHARS}
          value={value}
          onChange={(event) => {
            const input = event.target;
            try {
              const url =
                field.kind === "url" && input.value
                  ? new URL(input.value)
                  : null;
              input.setCustomValidity(
                url &&
                  (!["http:", "https:"].includes(url.protocol) ||
                    url.username ||
                    url.password)
                  ? "Use a full HTTP or HTTPS URL."
                  : "",
              );
            } catch {
              input.setCustomValidity("Use a full HTTP or HTTPS URL.");
            }
            setValue(input.value);
          }}
        />
      )}
      {error ? (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      ) : null}
      <div className="flex flex-wrap gap-2">
        <Button size="sm" type="submit" disabled={value === current}>
          Apply edit
        </Button>
        {edited ? (
          <Button
            size="sm"
            variant="ghost"
            type="button"
            onClick={() => {
              setValue(field.value);
              setError(onSave(field.value));
            }}
          >
            Restore original
          </Button>
        ) : null}
      </div>
    </form>
  );
}
