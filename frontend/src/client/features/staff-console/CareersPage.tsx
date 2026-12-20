import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download } from "lucide-react";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/client/components/ui/dialog";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { QueryView } from "./StaffParts";
import {
  dateTimeFormat,
  deleteJobApplication,
  jobApplicationCVUrl,
  jobApplicationsQueryOptions,
  setJobApplicationStatus,
  type JobApplication,
} from "./staffApi";

const statusLabel = (status: string) =>
  status.charAt(0).toUpperCase() + status.slice(1);

const sizeLabel = (bytes: number) =>
  bytes < 1024 * 1024
    ? `${Math.max(1, Math.round(bytes / 1024))} KB`
    : `${(bytes / 1024 / 1024).toFixed(1)} MB`;

/**
 * Every application sent from the careers page, newest first: who applied,
 * for which role, what they wrote, their CV, and where they are in hiring.
 */
export function CareersPage() {
  const applications = useQuery(jobApplicationsQueryOptions());
  const [status, setStatus] = useState("all");
  const [role, setRole] = useState("all");
  return (
    <QueryView query={applications}>
      {({ applications: rows, statuses }) => {
        if (rows.length === 0) {
          return (
            <p className="text-sm text-muted-foreground">
              No applications yet.
            </p>
          );
        }
        const roles = [...new Map(rows.map((a) => [a.role, a.roleTitle]))];
        const shown = rows.filter(
          (a) =>
            (status === "all" || a.status === status) &&
            (role === "all" || a.role === role),
        );
        return (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-2">
              {["all", ...statuses].map((s) => (
                <Button
                  key={s}
                  size="sm"
                  variant={status === s ? "default" : "outline"}
                  aria-pressed={status === s}
                  onClick={() => setStatus(s)}
                >
                  {s === "all" ? "All" : statusLabel(s)} (
                  {s === "all"
                    ? rows.length
                    : rows.filter((a) => a.status === s).length}
                  )
                </Button>
              ))}
              <select
                aria-label="Role"
                className="ml-auto h-8 rounded-md border border-border bg-background px-2 text-sm"
                value={role}
                onChange={(e) => setRole(e.target.value)}
              >
                <option value="all">All roles</option>
                {roles.map(([slug, title]) => (
                  <option key={slug} value={slug}>
                    {title}
                  </option>
                ))}
              </select>
            </div>
            {shown.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                No applications match these filters.
              </p>
            ) : (
              <ul className="space-y-4">
                {shown.map((a) => (
                  <ApplicationCard
                    key={a.id}
                    application={a}
                    statuses={statuses}
                  />
                ))}
              </ul>
            )}
          </div>
        );
      }}
    </QueryView>
  );
}

function ApplicationCard({
  application: a,
  statuses,
}: {
  application: JobApplication;
  statuses: string[];
}) {
  const queryClient = useQueryClient();
  const [confirmDelete, setConfirmDelete] = useState(false);
  const update = useMutation({
    mutationFn: (status: string) => setJobApplicationStatus(a.id, status),
    retry: false,
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ["staff", "careers"] }),
  });
  const links = a.links.split(/\r?\n/).filter((l) => /^https?:\/\//.test(l));
  return (
    <li className="space-y-3 rounded-xl border border-border bg-card p-4">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <span className="font-medium">{a.name}</span>
        <Badge variant="secondary">{a.roleTitle}</Badge>
        <Badge variant={a.status === "new" ? "default" : "outline"}>
          {statusLabel(a.status)}
        </Badge>
        <span className="ml-auto text-muted-foreground">
          {dateTimeFormat.format(new Date(a.createdAt))}
        </span>
      </div>
      <p className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground">
        <a href={`mailto:${a.email}`} className="hover:underline">
          {a.email}
        </a>
        <a
          href={`tel:${a.phone.replace(/[\s-]/g, "")}`}
          className="hover:underline"
        >
          {a.phone}
        </a>
        <span>{a.city}</span>
        <span>
          {a.experience} {a.experience === 1 ? "year" : "years"} experience
        </span>
      </p>
      <p className="text-sm whitespace-pre-wrap break-words">{a.note}</p>
      {links.length > 0 ? (
        <ul className="space-y-1 text-sm">
          {links.map((link) => (
            <li key={link} className="break-all">
              <a
                href={link}
                target="_blank"
                rel="noreferrer noopener"
                className="text-primary hover:underline"
              >
                {link}
              </a>
            </li>
          ))}
        </ul>
      ) : null}
      <div className="flex flex-wrap items-center gap-2">
        <Button
          size="sm"
          variant="outline"
          render={<a href={jobApplicationCVUrl(a.id)} download />}
        >
          <Download aria-hidden className="size-4" />
          CV ({sizeLabel(a.cvBytes)})
        </Button>
        <select
          aria-label={`Status of ${a.name}`}
          className="h-8 rounded-md border border-border bg-background px-2 text-sm"
          value={a.status}
          disabled={update.isPending}
          onChange={(e) => update.mutate(e.target.value)}
        >
          {statuses.map((s) => (
            <option key={s} value={s}>
              {statusLabel(s)}
            </option>
          ))}
        </select>
        <Button
          size="sm"
          variant="ghost"
          className="ml-auto text-destructive"
          onClick={() => setConfirmDelete(true)}
        >
          Delete
        </Button>
      </div>
      {update.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {getStandardErrorMessage(update.error)}
        </p>
      ) : null}
      {a.statusChangedAt ? (
        <p className="text-xs text-muted-foreground">
          {statusLabel(a.status)} by {a.statusChangedBy} on{" "}
          {dateTimeFormat.format(new Date(a.statusChangedAt))}
        </p>
      ) : null}
      {confirmDelete ? (
        <DeleteDialog application={a} onClose={() => setConfirmDelete(false)} />
      ) : null}
    </li>
  );
}

function DeleteDialog({
  application: a,
  onClose,
}: {
  application: JobApplication;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const remove = useMutation({
    mutationFn: () => deleteJobApplication(a.id),
    retry: false,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["staff", "careers"] });
      onClose();
    },
  });
  return (
    <Dialog
      open
      onOpenChange={(open) => !open && !remove.isPending && onClose()}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Delete this application?</DialogTitle>
          <DialogDescription>
            <strong>{a.name}</strong>, {a.roleTitle}. The application and CV are
            erased for good, for example when the candidate asks.
          </DialogDescription>
        </DialogHeader>
        {remove.isError ? (
          <p role="alert" className="text-sm text-destructive">
            {getStandardErrorMessage(remove.error)}
          </p>
        ) : null}
        <DialogFooter>
          <Button
            variant="outline"
            onClick={onClose}
            disabled={remove.isPending}
          >
            Cancel
          </Button>
          <Button
            variant="destructive"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {remove.isPending ? "Deleting…" : "Delete forever"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
