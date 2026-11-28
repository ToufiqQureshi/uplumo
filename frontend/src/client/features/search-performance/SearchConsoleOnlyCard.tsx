import { ExternalLink } from "lucide-react";
import { SectionHeader } from "@/client/components/PageHeader";
import { searchConsoleLinks } from "@/client/features/search-performance/searchIndexing";

/** Search Console reports that have no API, so Uplumo cannot show them. Each
 *  link opens Google's own screen for the connected property. */
export function SearchConsoleOnlyCard({ siteUrl }: { siteUrl: string }) {
  return (
    <section className="space-y-2 rounded-xl border bg-card p-4">
      <SectionHeader
        title="Only in Search Console"
        hint="Google gives these reports only on its own site."
      />
      <ul className="divide-y text-sm">
        {searchConsoleLinks(siteUrl).map((link) => (
          <li key={link.href}>
            <a
              href={link.href}
              target="_blank"
              rel="noopener noreferrer"
              className="flex flex-col gap-0.5 py-2 sm:flex-row sm:items-center sm:justify-between"
            >
              <span className="inline-flex items-center gap-1 font-medium underline-offset-4 hover:underline">
                {link.label}
                <ExternalLink className="size-3" aria-hidden />
              </span>
              <span className="text-muted-foreground">{link.purpose}</span>
            </a>
          </li>
        ))}
      </ul>
    </section>
  );
}
