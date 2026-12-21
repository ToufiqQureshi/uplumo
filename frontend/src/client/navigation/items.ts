import {
  Bookmark,
  Bot,
  Brain,
  ChartNoAxesCombined,
  ListChecks,
  MapPin,
  CircleHelp,
  Users,
  ClipboardCheck,
  CreditCard,
  Gift,
  FileText,
  Globe,
  LayoutDashboard,
  Link2,
  PenLine,
  Search,
  Sparkles,
  TrendingUp,
  Wrench,
} from "lucide-react";
import {
  linkOptions,
  type LinkOptions,
  type useMatchRoute,
} from "@tanstack/react-router";
import type { ComponentType } from "react";
import { GoogleGlyphMuted } from "@/client/features/gsc/GoogleGlyph";

// Labels match each page's own title, so the header breadcrumb and the page
// heading agree.
const projectNavItems = [
  {
    to: "/p/$projectId/ai-visibility" as const,
    label: "AI visibility",
    icon: Sparkles,
    badge: "New",
  },
  {
    to: "/p/$projectId" as const,
    label: "Dashboard",
    icon: LayoutDashboard,
    // Without exact matching, the index path is a prefix of every project
    // route and the Dashboard item would render active everywhere.
    activeOptions: { exact: true, includeSearch: false },
  },
  {
    to: "/p/$projectId/growmy" as const,
    label: "GrowMy",
    icon: Bot,
    badge: "New",
  },
  {
    to: "/p/$projectId/fix-it" as const,
    label: "Fix it",
    icon: Wrench,
    badge: "New",
  },
  {
    to: "/p/$projectId/next-actions" as const,
    label: "Next Actions",
    icon: ListChecks,
    badge: "New",
  },
  {
    to: "/p/$projectId/local-visibility" as const,
    label: "Local Visibility",
    icon: MapPin,
    badge: "New",
  },
  {
    to: "/p/$projectId/analytics" as const,
    label: "Analytics",
    icon: ChartNoAxesCombined,
  },
  {
    to: "/p/$projectId/search-performance" as const,
    label: "Google Search",
    icon: GoogleGlyphMuted,
  },
  {
    to: "/p/$projectId/rank-tracking" as const,
    label: "Tracked domains",
    icon: TrendingUp,
  },
  {
    to: "/p/$projectId/domain" as const,
    label: "Any domain",
    icon: Globe,
  },
  {
    to: "/p/$projectId/audit" as const,
    label: "Site Audit",
    icon: ClipboardCheck,
  },
  {
    to: "/p/$projectId/content-editor" as const,
    label: "Editor",
    icon: PenLine,
  },
  {
    to: "/p/$projectId/saved" as const,
    label: "Saved Keywords",
    icon: Bookmark,
  },
  {
    to: "/p/$projectId/keywords" as const,
    label: "Find keywords",
    icon: Search,
  },
  {
    to: "/p/$projectId/backlinks" as const,
    label: "Backlinks",
    icon: Link2,
  },
  {
    to: "/p/$projectId/reports" as const,
    label: "Reports",
    icon: FileText,
  },
  {
    to: "/p/$projectId/context" as const,
    label: "Context",
    icon: Brain,
  },
] as const;

type ProjectNavPath = (typeof projectNavItems)[number]["to"];

export type NavItem = {
  label: string;
  icon: ComponentType<{ className?: string }>;
  /** A short tag after the label, such as "New". */
  badge?: string;
  link: LinkOptions;
  /** Sibling pages shown as tabs above the page; the item opens the first. */
  tabs?: NavItem[];
};

type NavGroup = { label: string; items: NavItem[] };

// Project-independent. Rendered inside the project "Reports & setup" group when a
// project is selected, and on its own (connectNavGroup) when none is.
const aiNavItem: NavItem = {
  label: "Agent setup",
  icon: Bot,
  link: linkOptions({ to: "/ai" }),
};

// Shown only when no project is selected; with a project, Agent setup lives in
// the "Reports & setup" group below.
export const connectNavGroup: NavGroup = {
  label: "AI",
  items: [aiNavItem],
};

// One sidebar row for several related pages. The pages keep their own routes,
// so old links and each page's paid-query settings are untouched; switching a
// tab is the same navigation the sidebar used to do.
function tabbedItem(
  label: string,
  icon: NavItem["icon"],
  tabs: NavItem[],
  badge?: string,
): NavItem {
  return { label, icon, badge, link: tabs[0].link, tabs };
}

/** The page of `item` (itself or one of its tabs) the current URL is on. */
export function findActivePage(
  matchRoute: ReturnType<typeof useMatchRoute>,
  item: NavItem,
): NavItem | undefined {
  return (item.tabs ?? [item]).find((page) =>
    matchRoute({ ...page.link, fuzzy: !page.link.activeOptions?.exact }),
  );
}

// Pinned to the sidebar footer, above the account menu.
export const accountNavGroup: NavGroup = {
  label: "Account",
  items: [
    {
      label: "Billing",
      icon: CreditCard,
      link: linkOptions({ to: "/billing/plan" }),
    },
    {
      label: "Refer & earn",
      icon: Gift,
      link: linkOptions({ to: "/referrals" }),
    },
    {
      label: "Bugs & Feedback",
      icon: CircleHelp,
      link: linkOptions({ to: "/support" }),
    },
  ],
};

/** Shown above Billing only when the server confirms the user is staff. */
export const staffNavItem: NavItem = {
  label: "Staff console",
  icon: Users,
  link: linkOptions({ to: "/staff" }),
};

/** One project page's link, label and icon, shared by the nav and shortcuts. */
export function getProjectNavItem(
  projectId: string,
  path: ProjectNavPath,
): NavItem {
  const { label, icon, ...item } = projectNavItems.find(
    (navItem) => navItem.to === path,
  )!;
  return {
    label,
    icon,
    badge: "badge" in item ? item.badge : undefined,
    link: linkOptions({
      to: item.to,
      activeOptions: "activeOptions" in item ? item.activeOptions : undefined,
      params: { projectId },
      search: {},
    }),
  };
}

// Grouped by the job the user came to do, in plain words for owners who are
// not SEO experts. Related pages share one row and switch with tabs, so the
// sidebar fits one screen.
export function getProjectNavGroups(projectId: string): NavGroup[] {
  const item = (path: ProjectNavPath) => getProjectNavItem(projectId, path);

  return [
    {
      label: "Home",
      // GrowMy's weekly brief sits with the dashboard: both say where the
      // site stands.
      items: [item("/p/$projectId"), item("/p/$projectId/growmy")],
    },
    {
      label: "Customers & traffic",
      items: [
        // Two different things, so two rows: the visits Uplumo's own tracker
        // sees, and what Google Search Console and Analytics report.
        item("/p/$projectId/analytics"),
        item("/p/$projectId/search-performance"),
        item("/p/$projectId/ai-visibility"),
        item("/p/$projectId/local-visibility"),
      ],
    },
    {
      label: "Your website",
      items: [
        item("/p/$projectId/audit"),
        // Fixing titles and descriptions follows the audit that finds them.
        item("/p/$projectId/fix-it"),
        // One row for Google rankings: your tracked domains, a lookup of any
        // domain, and backlinks; none of them repeats elsewhere.
        tabbedItem("Rank Tracking", TrendingUp, [
          item("/p/$projectId/rank-tracking"),
          item("/p/$projectId/domain"),
          item("/p/$projectId/backlinks"),
        ]),
        // Keyword research serves writing, so it sits with the editor.
        tabbedItem("Content Editor", PenLine, [
          item("/p/$projectId/content-editor"),
          item("/p/$projectId/keywords"),
          item("/p/$projectId/saved"),
        ]),
      ],
    },
    {
      label: "Reports & setup",
      items: [
        item("/p/$projectId/reports"),
        tabbedItem("Setup", Brain, [item("/p/$projectId/context"), aiNavItem]),
      ],
    },
  ];
}
