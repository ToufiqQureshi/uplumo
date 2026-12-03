import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import {
  ignoreIssue,
  listIgnoredIssues,
  unignoreIssue,
  type IgnoredIssue,
} from "@/client/features/audit/auditApi";

const NONE: IgnoredIssue[] = [];

function queryKey(projectId: string) {
  return ["audit-ignored-issues", projectId];
}

/** The (issue type, page) pairs the user has ignored for this project. */
export function useIgnoredIssues(projectId: string | undefined) {
  const query = useQuery({
    queryKey: queryKey(projectId ?? ""),
    queryFn: async () =>
      (await listIgnoredIssues({ data: { projectId: projectId ?? "" } }))
        .ignored,
    enabled: Boolean(projectId),
  });
  return query.data ?? NONE;
}

/** Ignore and restore actions. Neither calls a paid provider, so no retries. */
export function useIgnoreActions(projectId: string | undefined) {
  const queryClient = useQueryClient();
  const options = (failure: string) => ({
    retry: false,
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: queryKey(projectId ?? "") }),
    onError: () => toast.error(failure),
  });
  const ignore = useMutation({
    mutationFn: (issue: IgnoredIssue) =>
      ignoreIssue({ data: { projectId: projectId ?? "", ...issue } }),
    ...options("Could not ignore this issue. Try again."),
  });
  const restore = useMutation({
    mutationFn: (issue: IgnoredIssue) =>
      unignoreIssue({ data: { projectId: projectId ?? "", ...issue } }),
    ...options("Could not restore this issue. Try again."),
  });
  return { ignore, restore };
}
