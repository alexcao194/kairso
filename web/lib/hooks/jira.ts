"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  deleteWorkspaceProjectJiraImport,
  getWorkspaceProjectJiraImport,
  getWorkspaceProjectJiraImports,
  postWorkspaceProjectJiraImportRun,
  postWorkspaceProjectJiraImportsApi,
  postWorkspaceProjectJiraImportsCsv,
} from "@/lib/api/endpoints";
import type { CreateJiraAPIImportRequest, CreateJiraCSVImportRequest, JiraImportResponse, RunJiraImportRequest } from "@/lib/api/schema";
import { downloadFile, safeFilename } from "@/lib/download";
import { qk } from "@/lib/query/keys";

const running = (s?: string) => s === "fetching" || s === "importing";

export const useJiraImports = (ws: string, projectId: string) =>
  useQuery({
    queryKey: qk.jiraImports(ws, projectId),
    queryFn: () => getWorkspaceProjectJiraImports(ws, projectId),
    enabled: !!ws && !!projectId,
    // Keep the list's badges moving while an import runs in the background.
    refetchInterval: (q) => (q.state.data?.items.some((i) => running(i.status)) ? 3000 : false),
  });

/** One import, polled while it reads from Jira or creates tasks. */
export const useJiraImport = (ws: string, projectId: string, id: string | null) =>
  useQuery({
    queryKey: qk.jiraImport(ws, projectId, id ?? ""),
    queryFn: () => getWorkspaceProjectJiraImport(ws, projectId, id!),
    enabled: !!ws && !!projectId && !!id,
    refetchInterval: (q) => (running(q.state.data?.status) ? 1200 : false),
  });

export function useJiraMutations(ws: string, projectId: string) {
  const qc = useQueryClient();
  const set = (data: JiraImportResponse) => {
    qc.setQueryData(qk.jiraImport(ws, projectId, data.id), data);
    qc.invalidateQueries({ queryKey: qk.jiraImports(ws, projectId), exact: true });
  };
  return {
    readCsv: useMutation({ mutationFn: (body: CreateJiraCSVImportRequest) => postWorkspaceProjectJiraImportsCsv(ws, projectId, body), onSuccess: set }),
    readApi: useMutation({ mutationFn: (body: CreateJiraAPIImportRequest) => postWorkspaceProjectJiraImportsApi(ws, projectId, body), onSuccess: set }),
    run: useMutation({
      mutationFn: ({ id, body }: { id: string; body: RunJiraImportRequest }) => postWorkspaceProjectJiraImportRun(ws, projectId, id, body),
      onSuccess: set,
    }),
    discard: useMutation({
      mutationFn: (id: string) => deleteWorkspaceProjectJiraImport(ws, projectId, id),
      onSuccess: () => qc.invalidateQueries({ queryKey: qk.jiraImports(ws, projectId), exact: true }),
    }),
  };
}

/** Downloads the project as a CSV for Jira's importer. */
export const exportJiraCsv = (ws: string, projectId: string, projectName: string) =>
  downloadFile(`/v1/workspaces/${encodeURIComponent(ws)}/projects/${encodeURIComponent(projectId)}/jira/export`, `${safeFilename(projectName)}-jira.csv`);
