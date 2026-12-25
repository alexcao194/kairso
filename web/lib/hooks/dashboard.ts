"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { getWorkspaceDashboard } from "@/lib/api/endpoints";
import { qk } from "@/lib/query/keys";

export interface DashboardParams {
  month: string;
  scope?: "all" | "mine";
  projectId?: string;
  moduleId?: string;
}

/** Monthly figures of the workspace, a project or the caller. The last month stays up while the next loads. */
export const useDashboard = (ws: string, params: DashboardParams) =>
  useQuery({ queryKey: qk.stats(ws, "dashboard", params), queryFn: () => getWorkspaceDashboard(ws, params), enabled: !!ws, placeholderData: keepPreviousData });
