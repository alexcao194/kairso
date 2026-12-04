"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  deleteWorkspaceProjectGit,
  getTaskGitLinks,
  getWorkspaceGit,
  getWorkspaceProjectGit,
  getWorkspaceProjectGitDeliveries,
  getWorkspaceProjectGitEvents,
  getWorkspaceProjectGitEventsSummary,
  postWorkspaceProjectGitRegenerateSecret,
  putWorkspaceProjectGit,
} from "@/lib/api/endpoints";
import type { ConnectionRequest, ConnectionResponse } from "@/lib/api/schema";
import { qk } from "@/lib/query/keys";

export const useGitConnections = (ws: string) =>
  useQuery({ queryKey: qk.gitConnections(ws), queryFn: () => getWorkspaceGit(ws), enabled: !!ws });

export const useGitConnection = (ws: string, projectId: string) =>
  useQuery({ queryKey: qk.gitConnection(ws, projectId), queryFn: () => getWorkspaceProjectGit(ws, projectId), enabled: !!ws && !!projectId });

export const useGitDeliveries = (ws: string, projectId: string, enabled: boolean) =>
  useQuery({
    queryKey: qk.gitDeliveries(ws, projectId),
    queryFn: () => getWorkspaceProjectGitDeliveries(ws, projectId),
    enabled: !!ws && !!projectId && enabled,
  });

export function useGitMutations(ws: string, projectId: string) {
  const qc = useQueryClient();
  const set = (data: ConnectionResponse) => {
    qc.setQueryData(qk.gitConnection(ws, projectId), data);
    qc.invalidateQueries({ queryKey: qk.gitConnections(ws) });
  };
  return {
    save: useMutation({ mutationFn: (body: ConnectionRequest) => putWorkspaceProjectGit(ws, projectId, body), onSuccess: set }),
    regenerate: useMutation({ mutationFn: () => postWorkspaceProjectGitRegenerateSecret(ws, projectId), onSuccess: set }),
    remove: useMutation({
      mutationFn: () => deleteWorkspaceProjectGit(ws, projectId),
      onSuccess: () => qc.invalidateQueries({ queryKey: ["git-connections", ws] }),
    }),
  };
}

export type GitEventFilters = { kind?: string; author?: string; ref?: string };

const PAGE = 30;

export const useGitEvents = (ws: string, projectId: string, filters: GitEventFilters) =>
  useInfiniteQuery({
    queryKey: qk.gitEvents(ws, projectId, filters),
    queryFn: ({ pageParam }) =>
      getWorkspaceProjectGitEvents(ws, projectId, {
        page: pageParam,
        limit: PAGE,
        kind: filters.kind || undefined,
        author: filters.author || undefined,
        ref: filters.ref || undefined,
      }),
    initialPageParam: 1,
    getNextPageParam: (last) => (last.hasMore ? last.page + 1 : undefined),
    enabled: !!ws && !!projectId,
  });

export const useGitSummary = (ws: string, projectId: string) =>
  useQuery({ queryKey: qk.gitSummary(ws, projectId), queryFn: () => getWorkspaceProjectGitEventsSummary(ws, projectId), enabled: !!ws && !!projectId });

export const useTaskGitLinks = (taskId: string) =>
  useQuery({ queryKey: qk.gitLinks(taskId), queryFn: () => getTaskGitLinks(taskId), enabled: !!taskId });
