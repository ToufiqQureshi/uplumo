import { useMutation } from "@tanstack/react-query";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { adsRequest, keywordInsights, type KeywordInsight } from "./adsApi";
import { AdsFailure } from "./AdsFailure";
import { lines } from "./wizardRules";

/** Whole numbers for positions: "2" rather than "2.0000001". */
const place = (position: number) => Math.round(position * 10) / 10;

function Why({ item }: { item: KeywordInsight }) {
  const where =
    item.position === null
      ? "tracked, not in the top results"
      : `ranks ${place(item.position)} on Google`;
  return (
    <span className="text-xs text-muted-foreground">
      {where}
      {item.positionSource === "search_console" ? " (Search Console)" : ""}
    </span>
  );
}

/**
 * Compares the typed keywords with what the project already knows: its stored
 * rank checks, its saved keywords and, when connected, Search Console. It runs
 * on the button, spends no Google Ads requests and no credits, and shows
 * nothing at all for keywords it has no data about.
 */
export function KeywordInsightsPanel({
  projectId,
  keywords,
  onAdd,
  onRemove,
}: {
  projectId: string;
  keywords: string;
  onAdd: (keyword: string) => void;
  onRemove: (keyword: string) => void;
}) {
  const check = useMutation({
    mutationFn: () =>
      adsRequest(projectId, "/keywords/insights", keywordInsights, {
        keywords: lines(keywords),
      }),
    retry: false,
  });
  const typed = new Set(lines(keywords).map((word) => word.toLowerCase()));
  const flagged = (check.data?.checked ?? []).filter((item) => item.flag);
  const suggestions = (check.data?.suggestions ?? []).filter(
    (item) => !typed.has(item.keyword.toLowerCase()),
  );
  const empty = check.data && flagged.length === 0 && suggestions.length === 0;
  return (
    <section
      className="space-y-3 rounded-lg border p-4"
      aria-label="Your own search data"
    >
      <div>
        <h3 className="text-sm font-semibold">Check against your own data</h3>
        <p className="text-xs text-muted-foreground">
          See where your site already ranks for these keywords and get ideas
          from your saved and tracked keywords and Search Console. Free: it uses
          no credits and no Google Ads requests.
        </p>
      </div>
      <Button
        type="button"
        variant="outline"
        disabled={check.isPending}
        onClick={() => check.mutate()}
      >
        {check.isPending ? "Checking…" : "Check my keywords"}
      </Button>
      <AdsFailure error={check.error} />
      {empty ? (
        <p className="text-xs text-muted-foreground">
          Nothing to compare yet: no rank checks or Search Console data cover
          these keywords.
        </p>
      ) : null}
      {flagged.length ? (
        <ul className="space-y-2" aria-label="Keywords you already rank for">
          {flagged.map((item) => (
            <li
              key={item.keyword}
              className="flex flex-wrap items-center justify-between gap-2 rounded-md bg-muted px-3 py-2 text-sm"
            >
              <span className="space-y-0.5">
                <span className="block font-medium">{item.keyword}</span>
                <Why item={item} />
              </span>
              <span className="flex flex-wrap items-center gap-2">
                {item.flag === "already_free" ? (
                  <>
                    <Badge variant="success">
                      You already get free clicks here
                    </Badge>
                    {item.estimatedSavingsUsd ? (
                      <span className="text-xs text-muted-foreground">
                        About ${Math.round(item.estimatedSavingsUsd)} of clicks
                        in 28 days at its usual Google price
                      </span>
                    ) : null}
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      onClick={() => onRemove(item.keyword)}
                    >
                      Remove
                    </Button>
                  </>
                ) : (
                  <Badge variant="info">Ads can fill this gap</Badge>
                )}
              </span>
            </li>
          ))}
        </ul>
      ) : null}
      {suggestions.length ? (
        <div className="space-y-2">
          <h4 className="text-sm font-medium">Ideas from your own data</h4>
          <ul className="flex flex-wrap gap-2">
            {suggestions.map((item) => (
              <li key={item.keyword}>
                <button
                  type="button"
                  className="flex items-center gap-1.5 rounded-full border px-3 py-1 text-sm hover:bg-muted"
                  onClick={() => onAdd(item.keyword)}
                  title={item.sources.join(", ").replaceAll("_", " ")}
                >
                  <span aria-hidden>+</span> {item.keyword}
                </button>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
    </section>
  );
}
