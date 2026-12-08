import { useMemo, useState } from "react";
import { toast } from "sonner";
import { useMutation } from "@tanstack/react-query";
import { Button } from "@/client/components/ui/button";
import { CreditCostHint } from "@/client/features/billing/credits/CreditCostHint";
import { formatCredits } from "@/client/features/billing/credits/format";
import {
  creditLevel,
  useBillingUsage,
} from "@/client/features/billing/usageApi";
import { domainIntentKey } from "@/client/features/domain/domainApi";
import { KeywordsTab } from "@/client/features/domain/components/KeywordsTab";
import { PagesTab } from "@/client/features/domain/components/PagesTab";
import { allowPurchase } from "@/client/lib/paidIntent";
import type { RankTrackingConfig } from "@/types/schemas/rank-tracking";
import { addTrackingKeywords } from "./rankTrackingApi";
import {
  isKeywordTracked,
  loadButtonLabel,
  trackedKeywordSet,
} from "./detailTabs";
import { useDomainTableState } from "./useDomainTableState";

export type KeywordsAddedResult = {
  added: number;
  checkTriggered: boolean;
  checkScheduledSoon: boolean;
};

type Kind = "keywords" | "pages";

const WHAT: Record<Kind, string> = {
  keywords: "keywords",
  pages: "pages",
};

/**
 * One Domain Overview table (keywords or pages) for the tracked domain. It
 * buys nothing until the customer clicks the load button: opening the tab is
 * free, and so is paging or sorting once loaded (the server answers from its
 * 12 hour cache).
 */
export function DomainResearchTab({
  kind,
  config,
  projectId,
  loaded,
  onLoad,
  rows,
  onKeywordsAdded,
}: {
  kind: Kind;
  config: RankTrackingConfig;
  projectId: string;
  loaded: boolean;
  onLoad: () => void;
  rows: readonly { keyword: string; matchCase?: boolean }[] | undefined;
  onKeywordsAdded: (result: KeywordsAddedResult) => void;
}) {
  if (!loaded) {
    return (
      <LoadGate
        what={WHAT[kind]}
        onLoad={() => {
          // The click is the purchase: only now may the table buy a report.
          allowPurchase(domainIntentKey(projectId, config.domain));
          onLoad();
        }}
      />
    );
  }
  return kind === "keywords" ? (
    <LoadedKeywords
      config={config}
      projectId={projectId}
      rows={rows}
      onKeywordsAdded={onKeywordsAdded}
    />
  ) : (
    <LoadedPages config={config} projectId={projectId} />
  );
}

function LoadGate({ what, onLoad }: { what: string; onLoad: () => void }) {
  const { data: usage } = useBillingUsage();
  const charged = usage !== undefined && creditLevel(usage) !== "not_charged";
  const cost = charged
    ? usage.costs.find((c) => c.feature === "domain_research")
    : undefined;
  return (
    <div className="flex flex-col items-start gap-2 px-4 py-6">
      <p className="text-sm text-muted-foreground">
        {what === "keywords"
          ? "Every keyword this domain ranks for in Google, not only the ones you track."
          : "The pages of this domain that bring the most search traffic."}
      </p>
      <Button onClick={onLoad}>
        {loadButtonLabel(what, cost ? formatCredits(cost.credits) : null)}
      </Button>
      {cost || !charged ? null : (
        <p className="text-xs text-muted-foreground">
          Paid: uses domain research credits
        </p>
      )}
      <p className="text-xs text-muted-foreground">
        Each new page, sort or filter is its own lookup; any you have seen in
        the last 12 hours is free.
      </p>
      <CreditCostHint feature="domain_research" />
    </div>
  );
}

function LoadedPages({
  config,
  projectId,
}: {
  config: RankTrackingConfig;
  projectId: string;
}) {
  const state = useDomainTableState(config);
  return (
    <div className="p-4">
      <PagesTab
        projectId={projectId}
        languageCode={config.languageCode}
        target={config.domain}
        hostname={config.domain}
        scope="subdomains"
        routeState={state.routeState}
        tabs={null}
        plainPagination
        setSearchParams={state.setSearchParams}
        onSortClick={state.onSortClick}
        onPageChange={state.onPageChange}
        onPageSizeChange={state.onPageSizeChange}
      />
    </div>
  );
}

function LoadedKeywords({
  config,
  projectId,
  rows,
  onKeywordsAdded,
}: {
  config: RankTrackingConfig;
  projectId: string;
  rows: readonly { keyword: string; matchCase?: boolean }[] | undefined;
  onKeywordsAdded: (result: KeywordsAddedResult) => void;
}) {
  const state = useDomainTableState(config);
  const tracked = useMemo(() => trackedKeywordSet(rows), [rows]);
  // Keywords added in this tab, until the results list catches up.
  const [added, setAdded] = useState<ReadonlySet<string>>(new Set());
  const track = useMutation({
    mutationFn: (keyword: string) =>
      addTrackingKeywords({
        data: { projectId, configId: config.id, keywords: [keyword] },
      }),
    onSuccess: (result, keyword) => {
      if (result.added === 0) {
        toast.info("That keyword is already tracked or too long to track");
        return;
      }
      setAdded(
        (current) => new Set([...current, ...trackedKeywordSet([{ keyword }])]),
      );
      onKeywordsAdded(result);
    },
  });
  return (
    <div className="p-4">
      <p className="mb-3 text-xs text-muted-foreground">
        Ranks here are DataForSEO estimates for the whole country, updated about
        monthly. The Rankings tab shows today&apos;s live check for your city
        and device, so the two can differ.
      </p>
      <KeywordsTab
        projectId={projectId}
        languageCode={config.languageCode}
        target={config.domain}
        hostname={config.domain}
        scope="subdomains"
        routeState={state.routeState}
        tabs={null}
        canSaveKeywords
        plainPagination
        tracking={{
          isTracked: (keyword) =>
            isKeywordTracked(tracked, keyword) ||
            isKeywordTracked(added, keyword),
          pendingKeyword: track.isPending ? (track.variables ?? "") : null,
          onTrack: (keyword) => {
            if (!track.isPending) track.mutate(keyword);
          },
        }}
        setSearchParams={state.setSearchParams}
        onSortClick={state.onSortClick}
        onPageChange={state.onPageChange}
        onPageSizeChange={state.onPageSizeChange}
      />
    </div>
  );
}
