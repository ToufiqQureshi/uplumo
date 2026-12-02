import { useEffect, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ArrowLeft, Loader2, Palette, StickyNote } from "lucide-react";
import { Button } from "@/client/components/ui/button";
import { Input } from "@/client/components/ui/input";
import { QueryError } from "@/client/components/QueryState";
import { Skeleton } from "@/client/components/ui/skeleton";
import { BuilderInspector } from "./BuilderInspector";
import { BuilderOutline } from "./BuilderOutline";
import { BuilderActions } from "./BuilderActions";
import {
  getReportOptions,
  loadReport,
  previewReport,
} from "./reportBuilderApi";
import { PageIntroEditor } from "./ReportTextEditors";
import { ChartNotesPanel } from "./ReportGoalsNotes";
import {
  defaultLayout,
  findWidget,
  readyLayout,
  updateWidget,
  type Layout,
} from "./reportLayout";
import { ReportPreviewFrame } from "./ReportPreviewFrame";
import {
  compareError,
  defaultReportTitle,
  periodInput,
  reportInput,
  reportPeriodError,
  ReportDateRange,
  savedPeriod,
  type ReportCompare,
  type ReportPeriod,
} from "./SiteReportPeriod";
import { WidgetPicker } from "./WidgetPicker";

const PREVIEW_DELAY_MS = 700;

/** Waits until edits stop before the preview reads again. */
function useSettled<T>(value: T, delay: number) {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return settled;
}

/** A saved report opened again: its id and everything it was built from. */
type Draft = {
  reportId: string;
  title: string;
  layout: Layout;
  period: ReportPeriod;
  compare: ReportCompare;
};

/** The client report builder. With `editReportId` it first loads that saved
 *  report (one stored row, no provider call) and saves over it. */
export function ReportBuilder({
  projectId,
  editReportId,
}: {
  projectId: string;
  editReportId?: string;
}) {
  const saved = useQuery({
    queryKey: ["reportBuilderInput", projectId, editReportId],
    queryFn: () => loadReport(projectId, editReportId ?? ""),
    enabled: Boolean(editReportId),
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  });
  if (!editReportId) return <BuilderScreen projectId={projectId} />;
  if (saved.isError) {
    return (
      <div className="mx-auto max-w-xl space-y-3 p-6">
        <QueryError error={saved.error} fallback="Could not open the report" />
        <Link
          to="/p/$projectId/reports/new"
          params={{ projectId }}
          className="text-sm font-medium underline"
        >
          Create a new report instead
        </Link>
      </div>
    );
  }
  if (!saved.data) return <Skeleton className="m-4 h-[70vh] rounded-xl" />;
  const { period, compare } = savedPeriod(saved.data);
  return (
    <BuilderScreen
      key={saved.data.reportId}
      projectId={projectId}
      draft={{
        reportId: saved.data.reportId,
        title: saved.data.title,
        layout: saved.data.layout,
        period,
        compare,
      }}
    />
  );
}

/** Pages and widgets on the left, the real report in the middle, the
 *  selected widget or the report style on the right. */
function BuilderScreen({
  projectId,
  draft,
}: {
  projectId: string;
  draft?: Draft;
}) {
  const [period, setPeriod] = useState<ReportPeriod>(
    () => draft?.period ?? { key: 28 },
  );
  const [compare, setCompare] = useState<ReportCompare>(
    () => draft?.compare ?? { mode: "previous" },
  );
  // The title follows the period and comparison until its author edits it.
  const [typedTitle, setTypedTitle] = useState<string | null>(
    draft?.title ?? null,
  );
  const title = typedTitle ?? defaultReportTitle(period, compare);
  const [styleOpen, setStyleOpen] = useState(false);
  const [notesOpen, setNotesOpen] = useState(false);
  const [layout, setLayout] = useState<Layout>(
    () => draft?.layout ?? defaultLayout(),
  );
  const [pageId, setPageId] = useState(() => layout.pages[0].id);
  const [widgetId, setWidgetId] = useState<string | null>(null);
  const [picking, setPicking] = useState(false);

  const periodError = reportPeriodError(period);
  // A bad comparison stops the preview and Save, not the suggestions.
  const error = periodError ?? compareError(period, compare);
  // Suggestions do not depend on the comparison, so changing it reads nothing.
  const optionsInput = periodInput(period);
  const input = reportInput(period, compare);
  const options = useQuery({
    queryKey: ["reportOptions", projectId, optionsInput],
    queryFn: () => getReportOptions(projectId, optionsInput),
    enabled: !periodError,
    staleTime: 5 * 60_000,
    retry: false,
  });
  const settled = useSettled(
    { input, title, layout: readyLayout(layout) },
    PREVIEW_DELAY_MS,
  );
  const preview = useQuery({
    queryKey: ["reportPreview", projectId, settled],
    queryFn: () =>
      previewReport(projectId, {
        ...settled.input,
        title: settled.title,
        layout: settled.layout,
      }),
    enabled: !error && settled.layout.pages.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
    retry: false,
  });

  const page = layout.pages.find((p) => p.id === pageId) ?? layout.pages[0];
  const selected = findWidget(layout, widgetId)?.widget ?? null;
  const skipped = preview.data?.skipped ?? [];
  const reason = skipped.find((s) => s.widgetId === widgetId)?.reason ?? null;

  // The server decides the comparison window; show its words, not a copy
  // of its date math. A range it cannot compare comes back as an error.
  const sentence =
    error || !preview.data || preview.isPlaceholderData
      ? ""
      : `${preview.data.period.label}, ${preview.data.period.compare}`;

  const loadLayout = (next: Layout) => {
    setLayout(next);
    setPageId(next.pages[0].id);
    setWidgetId(null);
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <header className="flex flex-wrap items-center gap-3 border-b bg-background px-4 py-3">
        <Link
          to="/p/$projectId/reports"
          params={{ projectId }}
          className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
        >
          <ArrowLeft className="size-4" />
          Reports
        </Link>
        <Input
          value={title}
          maxLength={120}
          aria-label="Report title"
          className="h-9 min-w-56 flex-1 text-base font-semibold"
          onChange={(event) => setTypedTitle(event.target.value)}
        />
        <BuilderActions
          projectId={projectId}
          title={title}
          layout={layout}
          period={period}
          compare={compare}
          disabled={Boolean(error) || preview.isError || !title.trim()}
          onLoad={loadLayout}
          reportId={draft?.reportId}
        />
      </header>
      <div
        role="group"
        aria-label="Period and comparison"
        className="flex flex-wrap items-center gap-x-5 gap-y-2 border-b bg-muted/30 px-4 py-2"
      >
        <ReportDateRange
          period={period}
          compare={compare}
          onApply={(nextPeriod, nextCompare) => {
            setPeriod(nextPeriod);
            setCompare(nextCompare);
          }}
        />
        {sentence ? (
          <p
            className="min-w-64 flex-1 text-sm text-foreground"
            aria-live="polite"
          >
            {sentence}
          </p>
        ) : null}
        <Button
          type="button"
          variant="outline"
          size="sm"
          aria-pressed={styleOpen && !selected}
          onClick={() => {
            setWidgetId(null);
            setNotesOpen(false);
            setStyleOpen(true);
          }}
        >
          <Palette data-icon="inline-start" />
          Style
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          aria-pressed={notesOpen && !selected}
          onClick={() => {
            setWidgetId(null);
            setStyleOpen(false);
            setNotesOpen(true);
          }}
        >
          <StickyNote data-icon="inline-start" />
          Chart notes
          {layout.notes?.length ? ` (${layout.notes.length})` : ""}
        </Button>
      </div>
      {error ? (
        <p
          role="alert"
          className="border-b bg-destructive/5 px-4 py-2 text-sm text-destructive"
        >
          {error}
        </p>
      ) : null}

      <div className="flex min-h-0 flex-1 flex-col lg:flex-row">
        <aside className="shrink-0 overflow-y-auto border-b bg-background p-3 lg:w-72 lg:border-b-0 lg:border-r">
          <BuilderOutline
            layout={layout}
            pageId={page.id}
            widgetId={widgetId}
            onChange={setLayout}
            onSelectPage={setPageId}
            onSelectWidget={(id) => {
              setWidgetId(id);
              if (id) {
                setStyleOpen(false);
                setNotesOpen(false);
              }
            }}
            onAddWidget={() => setPicking(true)}
          />
        </aside>

        <main className="min-w-0 flex-1 overflow-y-auto bg-muted/40 p-4">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
            <span>
              Live preview of “{page.title}” with this project's data
              {preview.isFetching ? (
                <Loader2 className="ml-2 inline size-3.5 animate-spin" />
              ) : null}
            </span>
            {skipped.length > 0 ? (
              <details className="relative">
                <summary className="cursor-pointer">
                  {skipped.length} widgets have no data yet
                </summary>
                <ul className="absolute right-0 z-10 mt-1 w-80 space-y-1 rounded-lg border bg-popover p-3 text-xs shadow-lg">
                  {skipped.map((s) => (
                    <li key={s.widgetId}>
                      <button
                        type="button"
                        className="text-left hover:underline"
                        onClick={() => {
                          const at = findWidget(layout, s.widgetId);
                          if (at) {
                            setPageId(at.page.id);
                            setWidgetId(s.widgetId);
                          }
                        }}
                      >
                        {s.reason}
                      </button>
                    </li>
                  ))}
                </ul>
              </details>
            ) : null}
          </div>
          <PageIntroEditor
            key={page.id}
            page={page}
            auto={preview.data?.text.pages[page.id]}
            onChange={(intro) =>
              setLayout({
                ...layout,
                pages: layout.pages.map((p) =>
                  p.id === page.id ? { ...p, intro } : p,
                ),
              })
            }
          />
          {preview.data ? (
            <ReportPreviewFrame
              html={preview.data.html}
              pageId={page.id}
              widgetId={widgetId}
            />
          ) : preview.isError ? (
            <QueryError
              error={preview.error}
              fallback="Could not build the preview"
              onRetry={() => void preview.refetch()}
              isRetrying={preview.isFetching}
            />
          ) : (
            <Skeleton className="h-[70vh] rounded-xl" />
          )}
        </main>

        {/* The side panel opens only for a selected widget or the report
            style, so the preview gets the whole width the rest of the time. */}
        {selected || styleOpen || notesOpen ? (
          <aside className="shrink-0 overflow-y-auto border-t bg-background p-4 lg:w-80 lg:border-l lg:border-t-0">
            {notesOpen && !selected ? (
              <ChartNotesPanel
                notes={layout.notes ?? []}
                onChange={(notes) => setLayout({ ...layout, notes })}
                onClose={() => setNotesOpen(false)}
              />
            ) : (
              <BuilderInspector
                theme={layout.theme}
                widget={selected}
                reason={reason}
                options={options.data}
                autoLines={
                  selected ? preview.data?.text.widgets[selected.id] : undefined
                }
                styleOpen={styleOpen}
                onTheme={(theme) => setLayout({ ...layout, theme })}
                onWidget={(widget) =>
                  setLayout(updateWidget(layout, widget.id, () => widget))
                }
                onClose={() => setWidgetId(null)}
                onCloseStyle={() => setStyleOpen(false)}
              />
            )}
          </aside>
        ) : null}
      </div>

      {picking ? (
        <WidgetPicker
          pageTitle={page.title}
          options={options.data}
          onClose={() => setPicking(false)}
          onAdd={(widget) => {
            setLayout({
              ...layout,
              pages: layout.pages.map((p) =>
                p.id === page.id
                  ? { ...p, widgets: [...p.widgets, widget] }
                  : p,
              ),
            });
            setWidgetId(widget.id);
            setPicking(false);
          }}
        />
      ) : null}
    </div>
  );
}
