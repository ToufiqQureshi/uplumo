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
) {
  const rules = [".toc{display:none}", ".page{break-before:auto}"];
  if (pageId) rules.push(`.page:not(#page-${safeId(pageId)}){display:none}`);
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

export function ReportPreviewFrame({
  html,
  pageId,
  widgetId,
}: {
  html: string;
  pageId: string | null;
  widgetId: string | null;
}) {
  return (
    <iframe
      className="h-full min-h-[70vh] w-full rounded-xl border bg-background shadow-sm"
      title="Report preview"
      sandbox={REPORT_IFRAME_SANDBOX}
      srcDoc={previewDocument(html, pageId, widgetId)}
    />
  );
}
