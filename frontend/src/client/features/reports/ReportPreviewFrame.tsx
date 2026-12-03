import { useEffect, useMemo, useState } from "react";
import {
  keepPreviousData,
  useQuery,
  type UseQueryResult,
} from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { Button } from "@/client/components/ui/button";
import { Skeleton } from "@/client/components/ui/skeleton";
import { QueryError } from "@/client/components/QueryState";
import { readyLayout, type Layout, type LayoutPage } from "./reportLayout";
import { previewReport, type ContentEdits } from "./reportBuilderApi";
import {
  reportInput,
  type ReportPeriod,
  type ReportCompare,
} from "./SiteReportPeriod";
import { PageIntroEditor } from "./ReportTextEditors";
import { REPORT_IFRAME_SANDBOX, reportCsp } from "@/shared/report-sandbox";

// The preview runs the report's own CSP minus the directives a meta tag
// cannot carry.
const previewCsp = reportCsp()
  .split("; ")
  .filter((directive) => !/^(sandbox|frame-ancestors)\b/.test(directive))
  .join("; ");

const safeId = (id: string) => id.replace(/[^A-Za-z0-9_-]/g, "");

/** Shows only the page being edited and outlines the selected widget. The
 *  frame has no scripts and no same-origin access, so this is all CSS. */
export function previewDocument(
  html: string,
  pageId: string | null,
  widgetId: string | null,
  coverOnly = false,
) {
  const rules = [".toc{display:none}", ".page{break-before:auto}"];
  if (coverOnly) {
    rules.push(".page{display:none}");
  } else if (pageId) {
    rules.push(
      `.page:not(#page-${safeId(pageId)}){display:none}`,
      ".presentation>.cover{display:none}",
    );
  }
  if (widgetId) {
    rules.push(
      `#w-${safeId(widgetId)}{outline:3px solid var(--accent);outline-offset:4px}`,
    );
  }
  return html.replace(
    "<head>",
    `<head><meta http-equiv="Content-Security-Policy" content="${previewCsp}"><style>${rules.join("")}</style>`,
  );
}

function ReportPreviewFrame({
  html,
  pageId,
  widgetId,
  coverOnly,
}: {
  html: string;
  pageId: string | null;
  widgetId: string | null;
  coverOnly?: boolean;
}) {
  return (
    <iframe
      className="h-full min-h-[70vh] w-full rounded-xl border bg-background shadow-sm"
      title="Report preview"
      sandbox={REPORT_IFRAME_SANDBOX}
      srcDoc={previewDocument(html, pageId, widgetId, coverOnly)}
    />
  );
}

export function PreviewCanvas({
  page,
  widgetId,
  coverOnly,
  preview,
  onCoverChange,
  onShowWidget,
  onIntro,
}: {
  page: LayoutPage;
  widgetId: string | null;
  coverOnly: boolean;
  preview: UseQueryResult<Awaited<ReturnType<typeof previewReport>>>;
  onCoverChange: (cover: boolean) => void;
  onShowWidget: (id: string) => void;
  onIntro: (intro: string | undefined) => void;
}) {
  const skipped = preview.data?.skipped ?? [];
  return (
    <section
      aria-label="Report preview canvas"
      className="min-w-0 flex-1 overflow-y-auto bg-muted/40 p-4"
    >
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
        <span>
          {coverOnly ? "Cover preview" : `Live preview of “${page.title}”`}
          {preview.isFetching ? (
            <Loader2 className="ml-2 inline size-3.5 animate-spin" />
          ) : null}
        </span>
        <Button
          type="button"
          size="sm"
          variant="ghost"
          onClick={() => onCoverChange(!coverOnly)}
        >
          {coverOnly ? "View page" : "View cover"}
        </Button>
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
                    onClick={() => onShowWidget(s.widgetId)}
                  >
                    {s.reason}
                  </button>
                </li>
              ))}
            </ul>
          </details>
        ) : null}
      </div>
      {!coverOnly ? (
        <PageIntroEditor
          key={page.id}
          page={page}
          auto={preview.data?.text.pages[page.id]}
          onChange={onIntro}
        />
      ) : null}
      {preview.data ? (
        <ReportPreviewFrame
          html={preview.data.html}
          pageId={page.id}
          widgetId={widgetId}
          coverOnly={coverOnly}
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
    </section>
  );
}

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

export function useReportPreview({
  projectId,
  period,
  compare,
  title,
  layout,
  contentEdits,
  contentOpen,
  error,
}: {
  projectId: string;
  period: ReportPeriod;
  compare: ReportCompare;
  title: string;
  layout: Layout;
  contentEdits: ContentEdits;
  contentOpen: boolean;
  error: string | undefined | null;
}) {
  const request = useMemo(
    () => ({
      input: reportInput(period, compare),
      title,
      layout: readyLayout(layout),
      contentEdits,
    }),
    [period, compare, title, layout, contentEdits],
  );
  const settled = useSettled(request, PREVIEW_DELAY_MS);
  const preview = useQuery({
    queryKey: ["reportPreview", projectId, settled, contentOpen],
    queryFn: () =>
      previewReport(projectId, {
        ...settled.input,
        title: settled.title,
        layout: settled.layout,
        contentEdits: settled.contentEdits,
        editContent: contentOpen || undefined,
      }),
    enabled: !error && settled.layout.pages.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
    retry: false,
  });
  const content = preview.data?.content;
  const previewCurrent = settled === request && !preview.isPlaceholderData;

  // The server decides the comparison window; show its words, not a copy
  // of its date math. A range it cannot compare comes back as an error.
  const sentence =
    error || !preview.data || preview.isPlaceholderData
      ? ""
      : `${preview.data.period.label}, ${preview.data.period.compare}`;

  const contentBlocksSave =
    Object.keys(contentEdits).length > 0 &&
    (!previewCurrent || !content || content.missing.length > 0);
  return { preview, content, previewCurrent, sentence, contentBlocksSave };
}
