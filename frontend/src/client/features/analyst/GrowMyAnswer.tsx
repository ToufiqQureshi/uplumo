import type { ComponentPropsWithoutRef, ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { ArrowRight } from "lucide-react";
import { Bar, BarChart, Line, LineChart } from "recharts";
import { z } from "zod";
import {
  ChartGrid,
  ChartXAxis,
  ChartYAxis,
} from "@/client/components/ChartAxes";
import { MARKDOWN_COMPONENTS } from "@/client/components/Markdown";
import { Button } from "@/client/components/ui/button";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
} from "@/client/components/ui/chart";
import { projectsQueryOptions } from "@/client/features/projects/projectQueries";
import { ownSitePath } from "./growmyView";

/** The Uplumo screens GrowMy may link to, as buttons. */
const SCREENS = [
  "fix-it",
  "audit",
  "rank-tracking",
  "search-performance",
  "next-actions",
];

/** A link to one of this website's screens, or null. */
export function screenLink(href: string | undefined, projectId: string) {
  if (!href) return null;
  const prefix = `/p/${projectId}/`;
  if (!href.startsWith(prefix)) return null;
  const screen = href.slice(prefix.length).split(/[/?#]/)[0];
  return SCREENS.includes(screen) ? href : null;
}

const chartSchema = z.object({
  title: z.string().max(120),
  kind: z.enum(["bar", "line"]),
  points: z
    .array(z.object({ label: z.string().max(60), value: z.number() }))
    .min(1)
    .max(31),
});

/** Parses a ```chart block; null when it is not a valid chart. */
export function parseChart(source: string) {
  try {
    const parsed = chartSchema.safeParse(JSON.parse(source));
    return parsed.success ? parsed.data : null;
  } catch {
    return null;
  }
}

function AnswerChart({ source }: { source: string }) {
  const chart = parseChart(source);
  if (!chart) {
    return (
      <pre className="my-2 overflow-x-auto rounded-lg bg-muted p-3 text-xs font-mono">
        {source}
      </pre>
    );
  }
  const config = { value: { label: chart.title, color: "var(--chart-1)" } };
  return (
    <figure className="my-3 space-y-1">
      <figcaption className="text-xs font-medium">{chart.title}</figcaption>
      <ChartContainer config={config} className="h-44 w-full">
        {chart.kind === "line" ? (
          <LineChart
            data={chart.points}
            margin={{ top: 8, right: 8, left: 0, bottom: 0 }}
          >
            <ChartGrid />
            <ChartXAxis dataKey="label" />
            <ChartYAxis />
            <ChartTooltip content={<ChartTooltipContent />} />
            <Line
              dataKey="value"
              type="monotone"
              stroke="var(--color-value)"
              strokeWidth={2}
              dot={false}
            />
          </LineChart>
        ) : (
          <BarChart
            data={chart.points}
            margin={{ top: 8, right: 8, left: 0, bottom: 0 }}
          >
            <ChartGrid />
            <ChartXAxis dataKey="label" />
            <ChartYAxis />
            <ChartTooltip content={<ChartTooltipContent />} />
            <Bar dataKey="value" fill="var(--color-value)" radius={4} />
          </BarChart>
        )}
      </ChartContainer>
    </figure>
  );
}

/**
 * One of GrowMy's answers: Markdown, where links to this website's Uplumo
 * screens become buttons and ```chart blocks become charts. Other links keep
 * the shared, http(s)-only handling.
 */
export function GrowMyAnswer({
  projectId,
  children: answer,
}: {
  projectId: string;
  children: string;
}) {
  const navigate = useNavigate();
  // Already cached by the project switcher: no extra request.
  const projects = useQuery(projectsQueryOptions());
  const domain = projects.data?.find((p) => p.id === projectId)?.domain ?? null;
  const components = {
    ...MARKDOWN_COMPONENTS,
    a: (props: ComponentPropsWithoutRef<"a">) => {
      const href = screenLink(props.href, projectId);
      if (!href) {
        // A bare link to the website's own page reads as its path.
        const own = ownSitePath(props.href, domain);
        if (own && props.children === props.href) {
          return MARKDOWN_COMPONENTS.a({
            ...props,
            title: props.href,
            children: own,
          });
        }
        return MARKDOWN_COMPONENTS.a(props);
      }
      return (
        <Button
          size="sm"
          variant="outline"
          className="mx-0.5 my-1 h-7"
          onClick={() => void navigate({ href })}
        >
          {props.children} <ArrowRight className="size-3.5" aria-hidden />
        </Button>
      );
    },
    // Blocks are drawn by code; pre only wraps the other block code.
    pre: ({ children }: { children?: ReactNode }) => <>{children}</>,
    code: ({ children, className }: ComponentPropsWithoutRef<"code">) => {
      const source = typeof children === "string" ? children : "";
      if (className === "language-chart") {
        return <AnswerChart source={source.trim()} />;
      }
      if (typeof className === "string" && className.startsWith("language-")) {
        return (
          <pre className="my-2 overflow-x-auto rounded-lg bg-muted p-3 text-xs font-mono">
            <code className={className}>{children}</code>
          </pre>
        );
      }
      // GrowMy often puts the website's own URLs in code spans.
      const own = ownSitePath(source.trim(), domain);
      if (own && source.trim() === source) {
        return MARKDOWN_COMPONENTS.code({ children: own, className });
      }
      return MARKDOWN_COMPONENTS.code({ children, className });
    },
  };
  return (
    <div className="space-y-2 text-sm">
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={components}>
        {answer}
      </ReactMarkdown>
    </div>
  );
}
