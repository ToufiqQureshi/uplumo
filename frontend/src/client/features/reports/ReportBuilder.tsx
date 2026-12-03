import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ArrowLeft, Palette, Pencil, StickyNote } from "lucide-react";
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
  type ContentEdits,
} from "./reportBuilderApi";
import { ReportContentEditor } from "./ReportContentEditor";
import { ChartNotesPanel } from "./ReportGoalsNotes";
import {
  defaultLayout,
  findWidget,
  updateWidget,
  type Layout,
} from "./reportLayout";
import { PreviewCanvas, useReportPreview } from "./ReportPreviewFrame";
import {
  compareError,
  defaultReportTitle,
  periodInput,
  reportPeriodError,
  ReportDateRange,
  savedPeriod,
  type ReportCompare,
  type ReportPeriod,
} from "./SiteReportPeriod";
import { WidgetPicker } from "./WidgetPicker";

/** A saved report opened again: its id and everything it was built from. */
type Draft = {
  reportId: string;
  title: string;
  layout: Layout;
  period: ReportPeriod;
  compare: ReportCompare;
  contentEdits?: ContentEdits;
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
        contentEdits: saved.data.contentEdits,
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
  const [panel, setPanel] = useState<"style" | "notes" | "content" | null>(
    null,
  );
  const contentOpen = panel === "content";
  const [coverOnly, setCoverOnly] = useState(false);
  const [contentEdits, setContentEdits] = useState<ContentEdits>(
    () => draft?.contentEdits ?? {},
  );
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
  const options = useQuery({
    queryKey: ["reportOptions", projectId, optionsInput],
    queryFn: () => getReportOptions(projectId, optionsInput),
    enabled: !periodError,
    staleTime: 5 * 60_000,
    retry: false,
  });
  const { preview, content, previewCurrent, sentence, contentBlocksSave } =
    useReportPreview({
      projectId,
      period,
      compare,
      title,
      layout,
      contentEdits,
      contentOpen,
      error,
    });

  const page = layout.pages.find((p) => p.id === pageId) ?? layout.pages[0];
  const selected = findWidget(layout, widgetId)?.widget ?? null;
  const skipped = preview.data?.skipped ?? [];
  const reason = skipped.find((s) => s.widgetId === widgetId)?.reason ?? null;
  const loadLayout = (next: Layout) => {
    setLayout(next);
    setPageId(next.pages[0].id);
    setWidgetId(null);
    setCoverOnly(false);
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
          contentEdits={contentEdits}
          period={period}
          compare={compare}
          disabled={
            Boolean(error) ||
            preview.isError ||
            !title.trim() ||
            contentBlocksSave
          }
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
          aria-pressed={panel === "style"}
          onClick={() => {
            setWidgetId(null);
            setPanel("style");
          }}
        >
          <Palette data-icon="inline-start" />
          Style
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          aria-pressed={panel === "notes"}
          onClick={() => {
            setWidgetId(null);
            setPanel("notes");
          }}
        >
          <StickyNote data-icon="inline-start" />
          Chart notes
          {layout.notes?.length ? ` (${layout.notes.length})` : ""}
        </Button>
        <Button
          type="button"
          variant={contentOpen ? "secondary" : "outline"}
          size="sm"
          aria-pressed={contentOpen}
          onClick={() => {
            setPanel(contentOpen ? null : "content");
          }}
        >
          <Pencil data-icon="inline-start" />
          Edit content
          {Object.keys(contentEdits).length
            ? ` (${Object.keys(contentEdits).length})`
            : ""}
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
            onSelectPage={(id) => {
              setPageId(id);
              setCoverOnly(false);
            }}
            onSelectWidget={(id) => {
              setWidgetId(id);
              if (id) {
                setCoverOnly(false);
                setPanel((current) => (current === "content" ? current : null));
              }
            }}
            onAddWidget={() => setPicking(true)}
          />
        </aside>

        <PreviewCanvas
          page={page}
          widgetId={widgetId}
          coverOnly={coverOnly}
          preview={preview}
          onCoverChange={setCoverOnly}
          onShowWidget={(id) => {
            const at = findWidget(layout, id);
            if (!at) return;
            setPageId(at.page.id);
            setWidgetId(id);
            setCoverOnly(false);
          }}
          onIntro={(intro) =>
            setLayout((current) => ({
              ...current,
              pages: current.pages.map((p) =>
                p.id === page.id ? { ...p, intro } : p,
              ),
            }))
          }
        />

        {/* The side panel opens only for a selected widget or the report
            style, so the preview gets the whole width the rest of the time. */}
        {selected || panel ? (
          <aside className="shrink-0 overflow-y-auto border-t bg-background p-4 lg:w-96 lg:border-l lg:border-t-0">
            {contentOpen ? (
              <ReportContentEditor
                key={`${page.id}/${widgetId ?? ""}`}
                content={content}
                loading={!previewCurrent || preview.isFetching}
                coverOnly={coverOnly}
                page={page}
                widgetId={widgetId}
                edits={contentEdits}
                onChange={setContentEdits}
                onScopeChange={setCoverOnly}
                onClose={() => setPanel(null)}
              />
            ) : panel === "notes" ? (
              <ChartNotesPanel
                notes={layout.notes ?? []}
                onChange={(notes) => setLayout({ ...layout, notes })}
                onClose={() => setPanel(null)}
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
                styleOpen={panel === "style"}
                onTheme={(theme) => setLayout({ ...layout, theme })}
                onWidget={(widget) =>
                  setLayout(updateWidget(layout, widget.id, () => widget))
                }
                onClose={() => setWidgetId(null)}
                onCloseStyle={() => setPanel(null)}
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
