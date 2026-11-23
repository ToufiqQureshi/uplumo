import { useEffect, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ArrowLeft, Loader2 } from "lucide-react";
import { Input } from "@/client/components/ui/input";
import { QueryError } from "@/client/components/QueryState";
import { Skeleton } from "@/client/components/ui/skeleton";
import { BuilderInspector } from "./BuilderInspector";
import { BuilderOutline } from "./BuilderOutline";
import { BuilderActions } from "./BuilderActions";
import { getReportOptions, previewReport } from "./reportBuilderApi";
import {
  defaultLayout,
  findWidget,
  updateWidget,
  type Layout,
} from "./reportLayout";
import { ReportPreviewFrame } from "./ReportPreviewFrame";
import {
  periodInput,
  reportPeriodError,
  reportPeriodLabel,
  SiteReportPeriod,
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

/** The client report builder: pages and widgets on the left, the real report
 *  in the middle, the selected widget or the report style on the right. */
export function ReportBuilder({ projectId }: { projectId: string }) {
  const [period, setPeriod] = useState<ReportPeriod>({ key: 28 });
  const [title, setTitle] = useState(
    () => `SEO report · ${reportPeriodLabel({ key: 28 })}`,
  );
  const [layout, setLayout] = useState<Layout>(() => defaultLayout());
  const [pageId, setPageId] = useState(() => layout.pages[0].id);
  const [widgetId, setWidgetId] = useState<string | null>(null);
  const [picking, setPicking] = useState(false);

  const periodError = reportPeriodError(period);
  const input = periodInput(period);
  const options = useQuery({
    queryKey: ["reportOptions", projectId, input],
    queryFn: () => getReportOptions(projectId, input),
    enabled: !periodError,
    staleTime: 5 * 60_000,
    retry: false,
  });
  const settled = useSettled({ input, title, layout }, PREVIEW_DELAY_MS);
  const preview = useQuery({
    queryKey: ["reportPreview", projectId, settled],
    queryFn: () =>
      previewReport(projectId, {
        ...settled.input,
        title: settled.title,
        layout: settled.layout,
      }),
    enabled: !periodError && settled.layout.pages.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
    retry: false,
  });

  const page = layout.pages.find((p) => p.id === pageId) ?? layout.pages[0];
  const selected = findWidget(layout, widgetId)?.widget ?? null;
  const skipped = preview.data?.skipped ?? [];
  const reason = skipped.find((s) => s.widgetId === widgetId)?.reason ?? null;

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
          onChange={(event) => setTitle(event.target.value)}
        />
        <SiteReportPeriod period={period} onChange={setPeriod} />
        <BuilderActions
          projectId={projectId}
          title={title}
          layout={layout}
          period={period}
          disabled={Boolean(periodError) || !title.trim()}
          onLoad={loadLayout}
        />
      </header>
      {periodError ? (
        <p
          role="alert"
          className="border-b bg-destructive/5 px-4 py-2 text-sm text-destructive"
        >
          {periodError}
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
            onSelectWidget={setWidgetId}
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

        <aside className="shrink-0 overflow-y-auto border-t bg-background p-4 lg:w-80 lg:border-l lg:border-t-0">
          <BuilderInspector
            theme={layout.theme}
            widget={selected}
            reason={reason}
            options={options.data}
            onTheme={(theme) => setLayout({ ...layout, theme })}
            onWidget={(widget) =>
              setLayout(updateWidget(layout, widget.id, () => widget))
            }
            onClose={() => setWidgetId(null)}
          />
        </aside>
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
