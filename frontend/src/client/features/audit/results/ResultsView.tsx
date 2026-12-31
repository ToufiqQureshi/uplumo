import { useEffect, useMemo, type ReactNode } from "react";
import { StatsStrip } from "@/client/features/audit/results/StatsStrip";
import { ShieldAlert } from "lucide-react";
import {
  exportIssues,
  exportPages,
  exportPerformance,
} from "@/client/features/audit/results/export";
import type { AuditResultsData } from "@/client/features/audit/results/types";
import { isLighthouseFailure } from "@/client/features/audit/results/AuditResultsTableFilterLogic";
import { IssuesView } from "@/client/features/audit/results/IssuesView";
import { partitionIgnoredIssues } from "@/client/features/audit/results/ignoredIssues";
import { useIgnoredIssues } from "@/client/features/audit/results/useIgnoredIssues";
import { PagesTable } from "@/client/features/audit/results/PagesTable";
import { ShopifyCrawlWarning } from "@/client/features/audit/results/ShopifyCrawlWarning";
import { RenderingWarnings } from "@/client/features/audit/results/RenderingWarnings";
import { AiReadinessCard } from "@/client/features/audit/results/AiReadinessCard";
import { OffPageCard } from "@/client/features/audit/results/OffPageCard";
import { PerformanceTable } from "@/client/features/audit/results/ResultsTables";
import { BotProtectionAdvice } from "@/client/features/audit/shared";
import { ExportMenu } from "@/client/components/ExportMenu";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/client/components/ui/alert";
import { Button } from "@/client/components/ui/button";

type ResultsTab = "issues" | "pages" | "performance";

const CHECKS_QUEUED = "external-checks-pending";
export function ResultsView({
  projectId,
  data,
  onTabChange,
  tab,
  siteBlocked,
}: {
  projectId: string;
  data: AuditResultsData;
  tab: string;
  onTabChange: (tab: ResultsTab) => void;
  /** The page already says bot protection blocked the whole site. */
  siteBlocked: boolean;
}) {
  const { audit, pages, lighthouse } = data;
  const ignoredPairs = useIgnoredIssues(projectId);
  // Ignored (issue type, page) pairs leave every count; the Issues tab lists
  // them apart so they can be restored.
  const { active, ignored: ignoredIssues } = useMemo(
    () => partitionIgnoredIssues(data.issues, ignoredPairs),
    [data.issues, ignoredPairs],
  );
  // "External link checks are queued" is the audit still working, not a
  // problem on the site: a notice, kept out of every count.
  const checksQueued = active.some(
    (issue) => issue.issueType === CHECKS_QUEUED,
  );
  const issues = useMemo(
    () => active.filter((issue) => issue.issueType !== CHECKS_QUEUED),
    [active],
  );
  const crawlStopped = issues.some(
    (issue) => issue.issueType === "crawl-rate-limited",
  );
  const hasPerformance = lighthouse.length > 0;
  useEffect(() => {
    if (tab === "pages" || tab === "performance") {
      document.getElementById(`audit-${tab}`)?.scrollIntoView();
    }
  }, [audit.id, tab]);
  const stats = useResultStats(pages, lighthouse);
  const blockedCount = useMemo(
    () => pages.filter((page) => page.fetchClass === "blocked").length,
    [pages],
  );
  const rateLimitedCount = useMemo(
    () => pages.filter((page) => page.fetchClass === "rate_limited").length,
    [pages],
  );

  // Shopify's own crawler-access signature is a real fix for a throttled or
  // refused crawl, so it replaces the generic advice for those stores.
  const shopifyLimited =
    audit.config.sitePlatform === "shopify" &&
    (blockedCount > 0 || rateLimitedCount > 0 || crawlStopped);

  return (
    <>
      {shopifyLimited && (
        <ShopifyCrawlWarning projectId={projectId} audit={audit} />
      )}

      {!shopifyLimited && !siteBlocked && blockedCount > 0 && (
        <Alert variant="warning">
          <ShieldAlert />
          <AlertTitle>
            Bot protection blocked our crawler on {blockedCount}{" "}
            {blockedCount === 1 ? "page" : "pages"}.
          </AlertTitle>
          <AlertDescription>
            <BotProtectionAdvice />
          </AlertDescription>
        </Alert>
      )}

      {!shopifyLimited && (rateLimitedCount > 0 || crawlStopped) && (
        <Alert variant="warning">
          <ShieldAlert />
          <AlertTitle>
            {crawlStopped
              ? "The crawl stopped early because of the site’s rate limit."
              : `The site rate limited us on ${rateLimitedCount} ${rateLimitedCount === 1 ? "page" : "pages"}.`}
          </AlertTitle>
          <AlertDescription>
            {crawlStopped
              ? "The requested cooldown exceeded the audit time limit, so some URLs were left unvisited. This report is incomplete. "
              : "Pages that returned 429 Too Many Requests could not be audited. "}
            Re-run the audit after the rate limit resets, or ask the site owner
            to allow the "Uplumo-Audit" crawler.
          </AlertDescription>
        </Alert>
      )}

      <RenderingWarnings data={data} />

      {checksQueued && (
        <Alert>
          <AlertTitle>
            External links and image sizes are still being checked.
          </AlertTitle>
          <AlertDescription>
            They run separately so the rest of the audit is ready sooner.
            Refresh this page in a few minutes to see them.
          </AlertDescription>
        </Alert>
      )}

      {data.checksNeedRescan ? (
        <Alert variant="warning">
          <ShieldAlert />
          <AlertTitle>Scan your site again for the latest checks.</AlertTitle>
          <AlertDescription>
            This saved audit did not measure all the current checks. Missing
            findings here do not mean those checks passed.
          </AlertDescription>
        </Alert>
      ) : null}

      <nav aria-label="Audit sections" className="flex flex-wrap gap-2">
        {(
          [
            ["issues", "Problems"],
            ["pages", "Pages"],
            ["performance", "Page speed"],
            [
              "sources",
              data.checksNeedRescan ? "Backlinks" : "AI readiness & backlinks",
            ],
          ] as const
        ).map(([section, label]) => (
          <Button
            key={section}
            variant="outline"
            size="sm"
            nativeButton={false}
            render={<a href={`#audit-${section}`} />}
            onClick={(event) => {
              if (
                event.metaKey ||
                event.ctrlKey ||
                event.shiftKey ||
                event.altKey
              )
                return;
              event.preventDefault();
              const target = document.getElementById(`audit-${section}`);
              target?.focus({ preventScroll: true });
              target?.scrollIntoView();
              if (section !== "sources") onTabChange(section);
            }}
          >
            {label}
          </Button>
        ))}
      </nav>

      <ResultsSection id="audit-issues" title="Problems" count={issues.length}>
        <IssuesView
          issues={issues}
          ignoredIssues={ignoredIssues}
          pages={pages}
          tabs={
            <ResultsExport
              onExport={(format) => exportIssues(issues, format)}
            />
          }
        />
      </ResultsSection>

      <StatsStrip
        pagesCrawled={audit.pagesCrawled}
        crawlComplete={audit.crawlComplete ?? null}
        pageLimit={audit.config.maxPages}
        issues={issues}
        totalLighthouse={lighthouse.length}
        averageResponseMs={stats.averageResponseMs}
        lighthouseSummary={stats.lighthouseSummary}
      />

      <ResultsSection
        id="audit-pages"
        title="Pages crawled"
        count={pages.length}
      >
        <PagesTable
          pages={pages}
          startUrl={audit.startUrl}
          issues={issues}
          tabs={
            <ResultsExport onExport={(format) => exportPages(pages, format)} />
          }
        />
      </ResultsSection>
      <ResultsSection
        id="audit-performance"
        title="Page speed"
        count={lighthouse.length}
      >
        <p className="text-sm text-muted-foreground">
          {hasPerformance
            ? "Lighthouse tests from Google PageSpeed Insights. Open a result for lab findings and Chrome UX Report data when available."
            : "No page speed results were saved for this audit."}
        </p>
        {hasPerformance && (
          <PerformanceTable
            key={audit.id}
            projectId={projectId}
            lighthouse={lighthouse}
            tabs={
              <ResultsExport
                onExport={(format) =>
                  exportPerformance(lighthouse, pages, format)
                }
              />
            }
          />
        )}
      </ResultsSection>
      <section
        id="audit-sources"
        aria-label={
          data.checksNeedRescan ? "Backlinks" : "AI readiness and backlinks"
        }
        tabIndex={-1}
        className="scroll-mt-4 space-y-4"
      >
        {!data.checksNeedRescan && (
          <AiReadinessCard
            issueTypes={issues.map((issue) => issue.issueType)}
            startedAt={audit.startedAt}
          />
        )}
        <OffPageCard projectId={projectId} startUrl={audit.startUrl} />
      </section>
    </>
  );
}

function useResultStats(
  pages: AuditResultsData["pages"],
  lighthouse: AuditResultsData["lighthouse"],
) {
  const averageResponseMs = useMemo(() => {
    if (pages.length === 0) return 0;
    const total = pages.reduce(
      (sum: number, page: AuditResultsData["pages"][number]) =>
        sum + (page.responseTimeMs ?? 0),
      0,
    );
    return Math.round(total / pages.length);
  }, [pages]);

  const lighthouseSummary = useMemo(() => {
    const failed = lighthouse.filter(
      (row: AuditResultsData["lighthouse"][number]) => isLighthouseFailure(row),
    ).length;
    const successful = lighthouse.filter(
      (row: AuditResultsData["lighthouse"][number]) =>
        !isLighthouseFailure(row),
    );
    const averageScore = (
      key: "performanceScore" | "seoScore" | "accessibilityScore",
    ) => {
      const values = successful
        .map((row: AuditResultsData["lighthouse"][number]) => row[key])
        .filter((value: number | null): value is number => value != null);
      if (values.length === 0) return null;
      const total = values.reduce((sum: number, value) => sum + value, 0);
      return Math.round(total / values.length);
    };

    return {
      failed,
      avgPerformance: averageScore("performanceScore"),
      avgSeo: averageScore("seoScore"),
      avgAccessibility: averageScore("accessibilityScore"),
    };
  }, [lighthouse]);

  return { averageResponseMs, lighthouseSummary };
}

function ResultsSection({
  id,
  title,
  count,
  children,
}: {
  id: string;
  title: string;
  count: number;
  children: ReactNode;
}) {
  return (
    <section
      id={id}
      tabIndex={-1}
      aria-labelledby={`${id}-title`}
      className="scroll-mt-4 space-y-2"
    >
      <h2 id={`${id}-title`} className="text-lg font-semibold">
        {title}{" "}
        <span className="text-sm font-normal tabular-nums text-muted-foreground">
          ({count})
        </span>
      </h2>
      {children}
    </section>
  );
}

function ResultsExport({
  onExport,
}: {
  onExport: (format: "csv" | "json" | "sheets") => void;
}) {
  return (
    <div className="flex justify-end border-b border-border px-4 py-2">
      <ExportMenu actions={["sheets", "csv", "json"]} onExport={onExport} />
    </div>
  );
}
