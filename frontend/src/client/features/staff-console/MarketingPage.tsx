import { useQuery } from "@tanstack/react-query";
import { Card, CardContent } from "@/client/components/ui/card";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/client/components/ui/table";
import { CountTable, QueryView } from "./StaffParts";
import { marketingQueryOptions, type FunnelStep } from "./staffApi";

const GROUPS = [
  { key: "count", label: "Everyone" },
  { key: "last30Days", label: "Last 30 days" },
  { key: "agencies", label: "Agencies" },
] as const;

/** Each group's steps, with the share of that group's own signups. */
function FunnelTable({ steps }: { steps: FunnelStep[] }) {
  const signedUp = steps[0];
  if (!signedUp) {
    return <p className="text-sm text-muted-foreground">No data yet.</p>;
  }
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Step</TableHead>
          {GROUPS.map((group) => (
            <TableHead key={group.key} className="text-right">
              {group.label}
            </TableHead>
          ))}
        </TableRow>
      </TableHeader>
      <TableBody>
        {steps.map((step) => (
          <TableRow key={step.label}>
            <TableCell>{step.label}</TableCell>
            {GROUPS.map(({ key }) => (
              <TableCell key={key} className="text-right tabular-nums">
                {step[key]}
                {signedUp[key] > 0
                  ? ` · ${Math.round((step[key] / signedUp[key]) * 100)}%`
                  : null}
              </TableCell>
            ))}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function Panel({
  title,
  className,
  children,
}: {
  title: string;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <Card className={className}>
      <CardContent className="space-y-3">
        <h2 className="text-lg font-semibold">{title}</h2>
        {children}
      </CardContent>
    </Card>
  );
}

export function MarketingPage() {
  const marketing = useQuery(marketingQueryOptions());
  return (
    <QueryView query={marketing}>
      {(m) => {
        // Every user has exactly one row here, answered or not.
        const users = m.workFor.reduce((sum, row) => sum + row.count, 0);
        return (
          <div className="grid gap-6 lg:grid-cols-2">
            <Panel title="Funnel: signup to paying" className="lg:col-span-2">
              <FunnelTable steps={m.funnel} />
              <p className="text-xs text-muted-foreground">
                Share is of that column&apos;s signups. Last 30 days is people
                who signed up in that time. Agencies chose &quot;My
                clients&quot; in onboarding. Staff and invited teammates are
                left out.
              </p>
            </Panel>
            <Panel title="How they found Uplumo">
              <CountTable rows={m.foundVia} />
            </Panel>
            <Panel title="What they want to do">
              <CountTable rows={m.interests} total={users} />
              <p className="text-xs text-muted-foreground">
                Users can pick more than one.
              </p>
            </Panel>
            <Panel title="Who they do SEO for">
              <CountTable rows={m.workFor} />
            </Panel>
          </div>
        );
      }}
    </QueryView>
  );
}
