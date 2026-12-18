import { useMemo } from "react";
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
import { DataTableTabs } from "@/client/components/table/DataTableToolbar";
import { TabsTrigger } from "@/client/components/ui/tabs";

type ResultsTab = "issues" | "pages" | "performance";

const CHECKS_QUEUED = "external-checks-pending";
export function ResultsView({
  projectId,
  data,
  onTabChange,
  tab,
}: {
  projectId: string;
  data: AuditResultsData;
  tab: string;
  onTabChange: (tab: ResultsTab) => void;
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
  const checksQueued = data.issues.some(
    (issue) => issue.issueType === CHECKS_QUEUED,
  );
  const issues = useMemo(
    () => active.filter((issue) => issue.issueType !== CHECKS_QUEUED),
    [active],
  );
  const crawlStopped = data.issues.some(
    (issue) => issue.issueType === "crawl-rate-limited",
  );
  const hasFullCoverage =
    audit.status === "completed" &&
    audit.crawlComplete === true &&
    pages.length > 0 &&
    !data.checksNeedRescan;
  const checksComplete =
    hasFullCoverage &&
    !checksQueued &&
    !data.issues.some(
      (issue) => issue.issueType === "external-checks-incomplete",
    );
  const hasPerformanceTab = lighthouse.length > 0;
  const activeTab =
    tab === "performance" && !hasPerformanceTab ? "issues" : tab;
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

  const tabs = (
    <ResultsHeader
      issueTypeCount={new Set(issues.map((issue) => issue.issueType)).size}
      pageCount={pages.length}
      lighthouseCount={lighthouse.length}
      hasPerformanceTab={hasPerformanceTab}
      activeTab={activeTab}
      onTabChange={onTabChange}
      onExport={(format) => {
        if (activeTab === "performance") {
          exportPerformance(lighthouse, pages, format);
          return;
        }
        if (activeTab === "issues") {
          exportIssues(issues, format);
          return;
        }
        exportPages(pages, format);
      }}
    />
  );

  return (
    <>
      {shopifyLimited && (
        <ShopifyCrawlWarning projectId={projectId} audit={audit} />
      )}

      {!shopifyLimited && blockedCount > 0 && (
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

      <StatsStrip
        pagesCrawled={audit.pagesCrawled}
        crawlComplete={audit.crawlComplete ?? null}
        pageLimit={audit.config.maxPages}
        issues={issues}
        totalLighthouse={activeTab === "performance" ? lighthouse.length : 0}
        averageResponseMs={stats.averageResponseMs}
        lighthouseSummary={stats.lighthouseSummary}
      />

      {activeTab === "issues" && (
        <IssuesView
          issues={issues}
          ignoredIssues={ignoredIssues}
          checksComplete={checksComplete}
          pages={pages}
          tabs={tabs}
        />
      )}
      {activeTab === "issues" && (
        <OffPageCard projectId={projectId} startUrl={audit.startUrl} />
      )}
      {activeTab === "pages" && (
        <PagesTable
          pages={pages}
          startUrl={audit.startUrl}
          issues={issues}
          tabs={tabs}
        />
      )}
      {activeTab === "performance" && (
        <PerformanceTable
          auditId={audit.id}
          projectId={projectId}
          lighthouse={lighthouse}
          pages={pages}
          tabs={tabs}
        />
      )}
      {activeTab === "issues" && hasFullCoverage && (
        <AiReadinessCard
          issueTypes={data.issues.map((issue) => issue.issueType)}
          urlsCrawled={audit.pagesCrawled}
        />
      )}
      {activeTab === "issues" && (
        <OffPageCard projectId={projectId} startUrl={audit.startUrl} />
      )}
    </>
  );
}

function useResultStats(
  pages: AuditResultsData["pages"],
  lighthouse: AuditResultsData["lighthouse"],
) {
  const averageResponseMs = useMemo(() => {
    const measuredTimes = pages
      .map((page) => page.responseTimeMs)
      .filter((value): value is number => value !== null);
    if (measuredTimes.length === 0) return null;
    const total = measuredTimes.reduce((sum, value) => sum + value, 0);
    return Math.round(total / measuredTimes.length);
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

function ResultsHeader({
  issueTypeCount,
  pageCount,
  lighthouseCount,
  hasPerformanceTab,
  activeTab,
  onTabChange,
  onExport,
}: {
  issueTypeCount: number;
  pageCount: number;
  lighthouseCount: number;
  hasPerformanceTab: boolean;
  activeTab: string;
  onTabChange: (tab: ResultsTab) => void;
  onExport: (format: "csv" | "json" | "sheets") => void;
}) {
  const tabs: Array<{ tab: ResultsTab; label: string }> = [
    { tab: "issues", label: `Issues (${issueTypeCount})` },
    { tab: "pages", label: `Pages (${pageCount})` },
    ...(hasPerformanceTab
      ? [
          {
            tab: "performance" as const,
            label: `Performance (${lighthouseCount})`,
          },
        ]
      : []),
  ];

  return (
    <DataTableTabs
      value={activeTab}
      onValueChange={(value) => {
        const next = tabs.find((item) => item.tab === value);
        if (next) onTabChange(next.tab);
      }}
      actions={
        <ExportMenu actions={["sheets", "csv", "json"]} onExport={onExport} />
      }
    >
      {tabs.map(({ label, tab }) => (
        <TabsTrigger key={tab} value={tab}>
          {label}
        </TabsTrigger>
      ))}
    </DataTableTabs>
  );
}
