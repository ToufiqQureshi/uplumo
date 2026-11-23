import { useMemo, useState } from "react";
import { Search } from "lucide-react";
import { cn } from "cn";
import { Button } from "@/client/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/client/components/ui/dialog";
import { Input } from "@/client/components/ui/input";
import type { ReportOptions } from "./reportBuilderApi";
import { newWidget, type Widget, type WidgetType } from "./reportLayout";
import { ShapeArt } from "./ShapeArt";
import { SOURCES, type SourceId } from "./widgetCatalog";
import { WidgetSettings } from "./WidgetSettings";

/** Why a source has nothing to show, or "" when it has data. */
function sourceStatus(
  section: string | undefined,
  options: ReportOptions | undefined,
) {
  if (!section || !options) return "";
  return options.sources[section] ?? "";
}

/** Step 1 a source, step 2 a widget, step 3 its settings. The preview
 *  behind the dialog shows the real numbers once it is added. */
export function WidgetPicker({
  pageTitle,
  options,
  onAdd,
  onClose,
}: {
  pageTitle: string;
  options: ReportOptions | undefined;
  onAdd: (widget: Widget) => void;
  onClose: () => void;
}) {
  const [sourceId, setSourceId] = useState<SourceId>("search");
  const [query, setQuery] = useState("");
  const [draft, setDraft] = useState<Widget>(() => newWidget("gsc_kpis"));
  const needle = query.trim().toLowerCase();
  const source = SOURCES.find((s) => s.id === sourceId) ?? SOURCES[0];
  const entries = useMemo(
    () =>
      needle
        ? SOURCES.flatMap((s) =>
            s.widgets.filter((w) =>
              `${w.label} ${w.description} ${s.label}`
                .toLowerCase()
                .includes(needle),
            ),
          )
        : source.widgets,
    [needle, source],
  );
  const pick = (type: WidgetType) => setDraft(newWidget(type));
  const reason = sourceStatus(
    SOURCES.find((s) => s.widgets.some((w) => w.type === draft.type))?.section,
    options,
  );
  const needsItems =
    (draft.type === "gsc_chosen_pages" || draft.type === "ga4_chosen_pages") &&
    (draft.options.items ?? []).length === 0;

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="max-h-[92vh] gap-0 overflow-hidden p-0 sm:max-w-[min(96vw,1180px)]">
        <DialogHeader className="border-b px-5 py-4">
          <DialogTitle>Add a widget to “{pageTitle}”</DialogTitle>
          <DialogDescription>
            Pick where the numbers come from, then what to show. Everything uses
            this project's own data.
          </DialogDescription>
        </DialogHeader>
        <div className="grid max-h-[68vh] min-h-0 grid-cols-1 overflow-y-auto md:grid-cols-[220px_minmax(0,1fr)_360px] md:overflow-hidden">
          <nav
            aria-label="Data source"
            className="space-y-1 border-b bg-muted/30 p-3 md:overflow-y-auto md:border-b-0 md:border-r"
          >
            <p className="px-2 pb-1 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
              1 · Source
            </p>
            {SOURCES.map((s) => {
              const status = sourceStatus(s.section, options);
              return (
                <button
                  key={s.id}
                  type="button"
                  aria-pressed={s.id === sourceId && !needle}
                  onClick={() => {
                    setQuery("");
                    setSourceId(s.id);
                    pick(s.widgets[0].type);
                  }}
                  className={cn(
                    "flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left transition-colors hover:bg-background",
                    s.id === sourceId &&
                      !needle &&
                      "bg-background shadow-sm ring-1 ring-border",
                  )}
                >
                  <span className="min-w-0 flex-1">
                    <span className="block text-sm font-medium">{s.label}</span>
                    <span
                      className={cn(
                        "flex items-center gap-1.5 text-xs",
                        status
                          ? "text-amber-700 dark:text-amber-300"
                          : "text-muted-foreground",
                      )}
                    >
                      {s.section ? (
                        <span
                          aria-hidden="true"
                          className={cn(
                            "size-1.5 rounded-full",
                            status ? "bg-amber-500" : "bg-emerald-500",
                          )}
                        />
                      ) : null}
                      {status ? "No data yet" : s.description}
                    </span>
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {s.widgets.length}
                  </span>
                </button>
              );
            })}
          </nav>
          <div className="space-y-2 border-b p-3 md:overflow-y-auto md:border-b-0 md:border-r">
            <label className="flex h-9 items-center gap-2 rounded-lg border px-2.5">
              <Search className="size-4 text-muted-foreground" />
              <Input
                value={query}
                placeholder="Search widgets"
                aria-label="Search widgets"
                className="h-8 border-0 px-0 shadow-none focus-visible:ring-0"
                onChange={(event) => setQuery(event.target.value)}
              />
            </label>
            <p className="px-1 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
              2 · Widget
            </p>
            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
              {entries.map((entry) => (
                <button
                  key={entry.type}
                  type="button"
                  aria-pressed={draft.type === entry.type}
                  onClick={() => pick(entry.type)}
                  className={cn(
                    "flex w-full flex-col gap-2.5 rounded-xl border p-2.5 text-left transition-colors hover:border-foreground/40",
                    draft.type === entry.type &&
                      "border-primary ring-2 ring-primary/30",
                  )}
                >
                  <span
                    className={cn(
                      "flex h-16 items-center justify-center rounded-lg bg-muted/60 text-muted-foreground",
                      draft.type === entry.type && "text-primary",
                    )}
                  >
                    <ShapeArt shape={entry.shape} className="h-9 w-16" />
                  </span>
                  <span className="min-w-0 px-0.5">
                    <span className="block text-sm font-medium">
                      {entry.label}
                    </span>
                    <span className="block text-xs text-muted-foreground">
                      {entry.description}
                    </span>
                  </span>
                </button>
              ))}
            </div>
            {entries.length === 0 ? (
              <p className="px-1 text-sm text-muted-foreground">
                No widget matches “{query}”.
              </p>
            ) : null}
          </div>
          <div className="space-y-4 p-5 md:overflow-y-auto">
            <p className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
              3 · Set it up
            </p>
            {reason ? (
              <p className="rounded-lg bg-amber-50 px-3 py-2 text-sm text-amber-900 dark:bg-amber-950/40 dark:text-amber-200">
                {reason} The widget will say so in the report until there is
                data.
              </p>
            ) : null}
            <WidgetSettings
              widget={draft}
              options={options}
              onChange={setDraft}
            />
          </div>
        </div>
        <DialogFooter className="border-t px-5 py-3">
          {needsItems ? (
            <p className="mr-auto self-center text-xs text-muted-foreground">
              Add at least one page to show.
            </p>
          ) : null}
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button disabled={needsItems} onClick={() => onAdd(draft)}>
            Add to page
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
