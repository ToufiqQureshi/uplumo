import { CircleAlert } from "lucide-react";
import { useState } from "react";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import type { QuestionInsight } from "../questionInsights";

const PAGES_SHOWN = 6;

/** A titled block inside an open question card. */
export function Section({
  title,
  hint,
  children,
}: {
  title: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <section className="flex flex-col gap-3">
      <div>
        <h3 className="text-sm font-semibold">{title}</h3>
        {hint ? <p className="text-sm text-muted-foreground">{hint}</p> : null}
      </div>
      {children}
    </section>
  );
}

/** The pages AI cited or found for the question, the customer's own first. */
export function Pages({ insight }: { insight: QuestionInsight }) {
  const [all, setAll] = useState(false);
  if (!insight.pages.length) return null;
  const shown = all ? insight.pages : insight.pages.slice(0, PAGES_SHOWN);
  const ownFound = insight.pages.some((p) => p.own);
  return (
    <Section
      title="Pages AI used"
      hint={
        insight.searchedEngines.length
          ? "“Cited” pages are linked in the answer. “Found” pages came up in AI's web search but were not used."
          : "Pages linked in the answer."
      }
    >
      <ul className="divide-y rounded-lg border">
        {shown.map((p) => (
          <li
            key={p.url}
            className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 px-4 py-2.5 text-sm"
          >
            <a
              href={p.url}
              target="_blank"
              rel="noopener noreferrer"
              className="min-w-0 flex-[1_1_16rem] hover:underline"
            >
              <span className="block truncate font-medium">
                {p.title || p.domain}
              </span>
              <span className="block truncate text-xs text-muted-foreground">
                {p.domain}
              </span>
            </a>
            <span className="flex shrink-0 items-center gap-2">
              {p.own ? <Badge>Your site</Badge> : null}
              <Badge variant={p.cited ? "secondary" : "outline"}>
                {p.cited ? "Cited" : "Found"}
              </Badge>
            </span>
          </li>
        ))}
      </ul>
      {insight.pages.length > PAGES_SHOWN ? (
        <Button
          variant="ghost"
          size="sm"
          className="w-fit"
          onClick={() => setAll(!all)}
        >
          {all ? "Show fewer" : `Show all ${insight.pages.length} pages`}
        </Button>
      ) : null}
      {!ownFound ? (
        <p className="flex items-center gap-2 text-sm text-muted-foreground">
          <CircleAlert aria-hidden className="size-4" />
          None of these pages is on your site.
        </p>
      ) : null}
    </Section>
  );
}

/** Cards, prices, ads and Google results the answers showed. */
export function Shown({ insight }: { insight: QuestionInsight }) {
  const { businesses, products, ads, google } = insight;
  if (!businesses.length && !products.length && !ads.length && !google)
    return null;
  return (
    <Section title="Also shown in the answers">
      <div className="grid gap-3 sm:grid-cols-2">
        {businesses.length ? (
          <MiniList title="Businesses with ratings">
            {businesses.map((b) => (
              <li key={b.name} className="flex justify-between gap-3">
                <span className="truncate">{b.name}</span>
                <span className="shrink-0 text-muted-foreground">
                  {b.rating !== null ? `${b.rating}★` : ""}
                  {b.reviews !== null ? ` · ${b.reviews} reviews` : ""}
                </span>
              </li>
            ))}
          </MiniList>
        ) : null}
        {products.length ? (
          <MiniList title="Prices">
            {products.map((p) => (
              <li key={p.title} className="flex justify-between gap-3">
                <span className="truncate">{p.title}</span>
                <span className="shrink-0 text-muted-foreground">
                  {p.price !== null ? `${p.price} ${p.currency}` : ""}
                </span>
              </li>
            ))}
          </MiniList>
        ) : null}
        {ads.length ? (
          <MiniList title="Ads">
            {ads.map((a) => (
              <li key={a.url} className="flex justify-between gap-3">
                <span className="truncate">{a.advertiser || a.title}</span>
                <span className="shrink-0 text-muted-foreground">
                  {a.domain}
                </span>
              </li>
            ))}
          </MiniList>
        ) : null}
        {google ? (
          <MiniList title="Google's top results">
            {google.results.map((r) => (
              <li key={r.url} className="flex justify-between gap-3">
                <span className="truncate">
                  {r.rank}. {r.domain}
                </span>
                {google.ownRank === r.rank ? <Badge>Your site</Badge> : null}
              </li>
            ))}
          </MiniList>
        ) : null}
      </div>
    </Section>
  );
}

function MiniList({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <div className="rounded-lg border p-4">
      <p className="mb-2 text-xs font-semibold tracking-wide text-muted-foreground uppercase">
        {title}
      </p>
      <ul className="flex flex-col gap-1.5 text-sm">{children}</ul>
    </div>
  );
}
