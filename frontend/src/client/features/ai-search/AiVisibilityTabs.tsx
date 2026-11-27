import { Link, useLocation } from "@tanstack/react-router";

const TABS = [
  { to: "/p/$projectId/ai-visibility", label: "Overview", sections: [""] },
  {
    to: "/p/$projectId/ai-visibility/prompts",
    label: "Answers",
    sections: ["/prompts"],
  },
  {
    to: "/p/$projectId/ai-visibility/test",
    label: "Research",
    sections: ["/test", "/research"],
  },
  {
    to: "/p/$projectId/ai-visibility/setup",
    label: "Setup",
    sections: ["/setup"],
  },
] as const;

const TAB_CLASS =
  "-mb-px inline-flex min-h-11 items-center border-b-2 border-transparent px-3 text-sm font-medium text-muted-foreground hover:text-foreground data-[active=true]:border-primary data-[active=true]:text-foreground";

/** The part of the address after /ai-visibility, such as "/test". */
function useSection(projectId: string) {
  const { pathname } = useLocation();
  const base = `/p/${projectId}/ai-visibility`;
  return pathname.replace(/\/$/, "").slice(base.length);
}

/** The sections of the AI visibility page, as links so each has its own URL. */
export function AiVisibilityTabs({ projectId }: { projectId: string }) {
  const section = useSection(projectId);
  return (
    <nav
      aria-label="AI visibility sections"
      className="-mx-1 overflow-x-auto overflow-y-hidden"
    >
      <ul className="flex min-w-max gap-1 border-b px-1">
        {TABS.map((tab) => {
          const active = (tab.sections as readonly string[]).includes(section);
          return (
            <li key={tab.to}>
              <Link
                to={tab.to}
                params={{ projectId }}
                data-active={active}
                aria-current={active ? "page" : undefined}
                className={TAB_CLASS}
              >
                {tab.label}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}

const TOOLS = [
  {
    to: "/p/$projectId/ai-visibility/test",
    section: "/test",
    label: "Test a question",
  },
  {
    to: "/p/$projectId/ai-visibility/research",
    section: "/research",
    label: "Look up any brand",
  },
] as const;

/** Switches between the two research tools; both spend only on submit. */
export function ResearchSwitch({ projectId }: { projectId: string }) {
  const section = useSection(projectId);
  return (
    <ul
      aria-label="Research tools"
      className="flex w-fit gap-1 rounded-lg border bg-muted p-1"
    >
      {TOOLS.map((tool) => {
        const active = tool.section === section;
        return (
          <li key={tool.to}>
            <Link
              to={tool.to}
              params={{ projectId }}
              data-active={active}
              aria-current={active ? "page" : undefined}
              className="inline-flex rounded-md px-3 py-1.5 text-sm font-medium text-muted-foreground hover:text-foreground data-[active=true]:bg-background data-[active=true]:text-foreground data-[active=true]:shadow-sm"
            >
              {tool.label}
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
