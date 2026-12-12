import type { Source } from "../sourceTypes";

const SHOWN = 5;

/** How many answers, and how many of those leave the customer out. */
function Count({ source }: { source: Source }) {
  return (
    <span className="shrink-0 text-right text-xs tabular-nums text-muted-foreground">
      {source.answers} answer{source.answers === 1 ? "" : "s"}
      {source.withoutYou > 0 ? (
        <span className="block text-destructive">
          {source.withoutYou} without you
        </span>
      ) : null}
    </span>
  );
}

function Group({
  title,
  hint,
  sources,
  children,
}: {
  title: string;
  hint: string;
  sources: Source[];
  children: (source: Source) => React.ReactNode;
}) {
  if (sources.length === 0) return null;
  return (
    <section className="flex flex-col gap-3 rounded-xl border bg-card p-5">
      <div>
        <h3 className="text-base font-semibold">{title}</h3>
        <p className="text-sm text-muted-foreground">{hint}</p>
      </div>
      <ol className="flex flex-col divide-y text-sm">
        {sources.slice(0, SHOWN).map((s) => (
          <li
            key={s.site}
            className="flex items-start justify-between gap-3 py-2"
          >
            <div className="min-w-0">{children(s)}</div>
            <Count source={s} />
          </li>
        ))}
      </ol>
      {sources.length > SHOWN ? (
        <p className="text-xs text-muted-foreground">
          and {sources.length - SHOWN} more
        </p>
      ) : null}
    </section>
  );
}

function PageLink({ page }: { page: Source["pages"][number] }) {
  return (
    <a
      href={page.url}
      target="_blank"
      rel="noreferrer noopener"
      className="block truncate text-xs text-muted-foreground underline underline-offset-2"
      title="The page AI read most here"
    >
      {page.title || page.url}
    </a>
  );
}

/**
 * The sites AI cites, split by what the customer can do about each: beat a
 * competitor's site, get listed where AI reads profiles, or get into the
 * articles AI reads. Hidden groups have no sites.
 */
export function SourceTypes({
  sources,
}: {
  sources: Record<Source["kind"], Source[]>;
}) {
  if (
    sources.business.length +
      sources.listing.length +
      sources.content.length ===
    0
  ) {
    return null;
  }
  return (
    <section aria-labelledby="sources-title" className="flex flex-col gap-3">
      <div>
        <h2 id="sources-title" className="text-lg font-semibold">
          Where AI gets its answers
        </h2>
        <p className="text-sm text-muted-foreground">
          Every site AI cited, sorted by what you can do about it. "Without you"
          counts answers that cite the site but do not name you.
        </p>
      </div>
      <div className="grid gap-4 lg:grid-cols-3">
        <Group
          title="Competitor websites"
          hint="Businesses whose own site AI used. Open the page AI read and compare it with yours."
          sources={sources.business}
        >
          {(s) => (
            <>
              <p className="truncate font-medium">{s.name}</p>
              {s.name !== s.site ? (
                <p className="truncate text-xs text-muted-foreground">
                  {s.site}
                </p>
              ) : null}
              {s.pages[0] ? <PageLink page={s.pages[0]} /> : null}
            </>
          )}
        </Group>
        <Group
          title="Listings and profiles"
          hint="Sites where AI read a page about one business. Open the page AI read and get a page like it for you."
          sources={sources.listing}
        >
          {(s) => (
            <>
              <p className="truncate font-medium">{s.site}</p>
              <p
                className={
                  s.youListed
                    ? "text-xs text-success"
                    : "text-xs font-medium text-destructive"
                }
              >
                {s.youListed
                  ? "AI read your page here"
                  : "No page about you was cited here"}
              </p>
              {s.profiles.length > 0 ? (
                <p className="truncate text-xs text-muted-foreground">
                  Pages about {s.profiles.join(", ")}
                </p>
              ) : null}
              {s.pages[0] ? <PageLink page={s.pages[0]} /> : null}
            </>
          )}
        </Group>
        <Group
          title="Articles and other pages"
          hint="Guides, lists, news and posts AI read. Get mentioned in them."
          sources={sources.content}
        >
          {(s) => (
            <>
              <p className="truncate font-medium">{s.site}</p>
              {s.pages[0] ? <PageLink page={s.pages[0]} /> : null}
            </>
          )}
        </Group>
      </div>
    </section>
  );
}
