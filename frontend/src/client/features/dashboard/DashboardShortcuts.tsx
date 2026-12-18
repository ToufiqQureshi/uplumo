import { Link } from "@tanstack/react-router";
import { ArrowRight } from "lucide-react";
import { getProjectNavItem } from "@/client/navigation/items";

// The three starter jobs people open Uplumo for, each with a plain-language
// line on what the page answers.
const SHORTCUTS = [
  {
    path: "/p/$projectId/audit",
    label: "Check my site",
    description: "See what is broken and what to fix first.",
  },
  {
    path: "/p/$projectId/ai-visibility",
    label: "See where AI mentions me",
    description: "See which saved answers name or link to your site.",
  },
  {
    path: "/p/$projectId/search-performance",
    label: "Open Google search data",
    description: "See which searches bring clicks.",
    disconnected: "Connect Search Console to see which searches bring clicks.",
  },
] as const;

export function DashboardShortcuts({
  projectId,
  gscConnected,
}: {
  projectId: string;
  gscConnected: boolean;
}) {
  return (
    <nav aria-label="Shortcuts">
      <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {SHORTCUTS.map((shortcut) => {
          const { path, label } = shortcut;
          const description =
            "disconnected" in shortcut && !gscConnected
              ? shortcut.disconnected
              : shortcut.description;
          const { icon: Icon, link } = getProjectNavItem(projectId, path);
          return (
            <li key={path}>
              <Link
                {...link}
                className="group flex h-full items-start gap-3 rounded-xl border border-border bg-card p-4 shadow-xs transition-colors hover:border-primary/40"
              >
                <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
                  <Icon className="size-4" />
                </span>
                <span className="min-w-0 flex-1 space-y-0.5">
                  <span className="flex items-center gap-1 text-sm font-semibold">
                    {label}
                    <ArrowRight
                      aria-hidden
                      className="size-3.5 text-muted-foreground transition-transform group-hover:translate-x-0.5"
                    />
                  </span>
                  <span className="block text-sm text-muted-foreground">
                    {description}
                  </span>
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
