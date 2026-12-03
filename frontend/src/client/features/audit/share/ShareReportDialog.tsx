import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, Share2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/client/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/client/components/ui/dialog";
import { Input } from "@/client/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/client/components/ui/select";
import { Spinner } from "@/client/components/ui/spinner";
import {
  createAuditShare,
  listAuditShares,
  revokeAuditShare,
  SHARE_EXPIRY_DAYS,
  SHARE_ROLE_LABELS,
  SHARE_ROLES,
  type ShareRole,
} from "@/client/features/audit/share/shareApi";
import { formatDate } from "@/client/features/audit/shared";

const ROLE_ITEMS = SHARE_ROLES.map((role) => ({
  value: role,
  label: SHARE_ROLE_LABELS[role],
}));
const EXPIRY_ITEMS = SHARE_EXPIRY_DAYS.map((days) => ({
  value: String(days),
  label: days === 1 ? "1 day" : `${days} days`,
}));

const ROLE_HINTS: Record<ShareRole, string> = {
  developer: "Technical fixes and code examples.",
  seo: "Rankings, crawling and search appearance.",
  content: "Titles, descriptions, headings and copy.",
};

async function copyText(text: string) {
  if (!navigator.clipboard?.writeText) {
    toast.error("Clipboard access is not available in this browser");
    return;
  }
  try {
    await navigator.clipboard.writeText(text);
    toast.success("Link copied");
  } catch {
    toast.error("Could not copy the link");
  }
}

/**
 * Creates, copies and revokes read-only links to one role's view of a finished
 * audit. Nothing here calls a paid provider.
 */
export function ShareReportDialog({
  projectId,
  auditId,
}: {
  projectId: string;
  auditId: string;
}) {
  const [open, setOpen] = useState(false);
  const [role, setRole] = useState<ShareRole>("developer");
  const [days, setDays] = useState("30");
  const [newLink, setNewLink] = useState<string | null>(null);
  const queryClient = useQueryClient();
  const sharesKey = ["audit-shares", projectId, auditId];

  const sharesQuery = useQuery({
    queryKey: sharesKey,
    queryFn: () => listAuditShares({ data: { projectId, auditId } }),
    enabled: open,
  });

  const createMutation = useMutation({
    mutationFn: () =>
      createAuditShare({
        data: { projectId, auditId, role, expiresInDays: Number(days) },
      }),
    onSuccess: (created) => {
      setNewLink(created.url);
      void queryClient.invalidateQueries({ queryKey: sharesKey });
    },
  });

  const revokeMutation = useMutation({
    mutationFn: (shareId: string) =>
      revokeAuditShare({ data: { projectId, auditId, shareId } }),
    onSuccess: () => {
      toast.success("Link revoked");
      void queryClient.invalidateQueries({ queryKey: sharesKey });
    },
  });

  return (
    <>
      <Button variant="outline" onClick={() => setOpen(true)}>
        <Share2 />
        Share report
      </Button>
      <Dialog
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          if (!next) setNewLink(null);
        }}
      >
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Share this audit</DialogTitle>
            <DialogDescription>
              Anyone with the link can read the report for one role. They do not
              need an account. The link stops working when it expires or when
              you revoke it.
            </DialogDescription>
          </DialogHeader>

          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1 text-sm font-medium">
              Report for
              <Select
                items={ROLE_ITEMS}
                value={role}
                onValueChange={(next) => {
                  if (next !== null) setRole(next);
                }}
              >
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {ROLE_ITEMS.map((item) => (
                    <SelectItem key={item.value} value={item.value}>
                      {item.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </label>
            <label className="space-y-1 text-sm font-medium">
              Link expires after
              <Select
                items={EXPIRY_ITEMS}
                value={days}
                onValueChange={(next) => {
                  if (next !== null) setDays(next);
                }}
              >
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {EXPIRY_ITEMS.map((item) => (
                    <SelectItem key={item.value} value={item.value}>
                      {item.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </label>
          </div>
          <p className="text-xs text-muted-foreground">{ROLE_HINTS[role]}</p>

          <Button
            onClick={() => createMutation.mutate()}
            disabled={createMutation.isPending}
          >
            {createMutation.isPending ? <Spinner /> : null}
            Create link
          </Button>

          {newLink ? (
            <div className="space-y-1">
              <p className="text-sm font-medium">
                Copy this link now. It is shown only once.
              </p>
              <div className="flex gap-2">
                <Input readOnly value={newLink} aria-label="Share link" />
                <Button
                  variant="outline"
                  onClick={() => void copyText(newLink)}
                >
                  <Copy />
                  Copy
                </Button>
              </div>
            </div>
          ) : null}

          <div className="space-y-2">
            <h3 className="text-sm font-medium">Active links</h3>
            {sharesQuery.isPending ? (
              <Spinner />
            ) : sharesQuery.isError ? (
              <p className="text-sm text-destructive">
                Could not load the links.
              </p>
            ) : sharesQuery.data.shares.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                No active links yet.
              </p>
            ) : (
              <ul className="divide-y rounded-md border">
                {sharesQuery.data.shares.map((share) => (
                  <li
                    key={share.id}
                    className="flex items-center justify-between gap-3 px-3 py-2 text-sm"
                  >
                    <span>
                      {SHARE_ROLE_LABELS[share.role]} report
                      <span className="block text-xs text-muted-foreground">
                        Expires {formatDate(share.expiresAt)}
                      </span>
                    </span>
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={revokeMutation.isPending}
                      onClick={() => revokeMutation.mutate(share.id)}
                    >
                      Revoke
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
