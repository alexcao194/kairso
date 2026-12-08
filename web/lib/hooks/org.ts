"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  deleteWorkspaceOfficeBuilding,
  deleteWorkspaceOfficeFloor,
  deleteWorkspaceOfficeSeat,
  deleteWorkspaceOrgChartNode,
  deleteWorkspaceRole,
  getWorkspaceMembers,
  getWorkspaceOffice,
  getWorkspaceOfficeFloor,
  getWorkspaceOrgChart,
  getWorkspaceRoles,
  patchWorkspaceOfficeBuilding,
  patchWorkspaceOfficeFloor,
  patchWorkspaceOrgChartNode,
  patchWorkspaceRole,
  postWorkspaceOfficeBuildings,
  postWorkspaceOfficeFloors,
  postWorkspaceOrgChartNodes,
  postWorkspaceRoles,
  putWorkspaceMemberRoles,
  putWorkspaceOfficeSeat,
} from "../api/endpoints";
import type {
  CreateFloorRequest,
  CreateOrgNodeRequest,
  CreateRoleRequest,
  FloorDetailResponse,
  OfficeResponse,
  OrgChartResponse,
  SeatResponse,
  UpdateFloorRequest,
  UpdateOrgNodeRequest,
  UpdateRoleRequest,
  WorkspaceMemberResponse,
} from "../api/schema";
import { fetchAll } from "../query/paged";
import { qk } from "../query/keys";
import { useToast } from "../toast/ToastProvider";

/** Accepted workspace members (pending invitations left out). */
export function useAcceptedMembers(ws: string) {
  const q = useQuery({ queryKey: [...qk.members(ws), "all"], queryFn: () => fetchAll((p) => getWorkspaceMembers(ws, p)), enabled: !!ws });
  const members: WorkspaceMemberResponse[] = (q.data ?? []).filter((m) => m.status === "accepted");
  return { members, isLoading: q.isLoading };
}

// ---- Custom roles ----

export const useCustomRoles = (ws: string) =>
  useQuery({ queryKey: qk.customRoles(ws), queryFn: () => getWorkspaceRoles(ws), enabled: !!ws });

export function useRoleMutations(ws: string) {
  const qc = useQueryClient();
  const toast = useToast();
  // Roles carry permissions: refresh the matrix and "mine" too (same "members" root).
  const refresh = () => qc.invalidateQueries({ queryKey: qk.members(ws) });
  const opts = { onSuccess: refresh, onError: (e: unknown) => toast.error(e) };
  return {
    create: useMutation({ mutationFn: (body: CreateRoleRequest) => postWorkspaceRoles(ws, body), ...opts }),
    update: useMutation({ mutationFn: (v: { id: string; body: UpdateRoleRequest }) => patchWorkspaceRole(ws, v.id, v.body), ...opts }),
    remove: useMutation({ mutationFn: (id: string) => deleteWorkspaceRole(ws, id), ...opts }),
    assign: useMutation({ mutationFn: (v: { userId: string; roleIds: string[] }) => putWorkspaceMemberRoles(ws, v.userId, { roleIds: v.roleIds }), ...opts }),
  };
}

/** userId → custom roles they hold, in role order. */
export function rolesByMember(roles: { id: string; memberIds: string[] }[] | undefined) {
  const out = new Map<string, string[]>();
  for (const r of roles ?? []) for (const uid of r.memberIds) out.set(uid, [...(out.get(uid) ?? []), r.id]);
  return out;
}

// ---- Org chart ----

export const useOrgChart = (ws: string) =>
  useQuery({ queryKey: qk.orgChart(ws), queryFn: () => getWorkspaceOrgChart(ws), enabled: !!ws });

export function useOrgChartMutations(ws: string) {
  const qc = useQueryClient();
  const toast = useToast();
  const set = (data: OrgChartResponse) => qc.setQueryData(qk.orgChart(ws), data);
  const onError = (e: unknown) => {
    toast.error(e);
    qc.invalidateQueries({ queryKey: qk.orgChart(ws) });
  };
  return {
    create: useMutation({ mutationFn: (body: CreateOrgNodeRequest) => postWorkspaceOrgChartNodes(ws, body), onSuccess: set, onError }),
    update: useMutation({
      mutationFn: (v: { id: string; body: UpdateOrgNodeRequest }) => patchWorkspaceOrgChartNode(ws, v.id, v.body),
      // Moves show at once; the server's answer replaces the guess.
      onMutate: (v) => {
        const prev = qc.getQueryData<OrgChartResponse>(qk.orgChart(ws));
        if (!prev || (v.body.parentId === undefined && v.body.position === undefined)) return;
        const nodes = prev.nodes.map((n) =>
          n.id !== v.id ? n : { ...n, parentId: v.body.parentId === undefined ? n.parentId : v.body.parentId || undefined, position: v.body.position ?? 1e9 },
        );
        qc.setQueryData(qk.orgChart(ws), { nodes });
      },
      onSuccess: set,
      onError,
    }),
    remove: useMutation({ mutationFn: (id: string) => deleteWorkspaceOrgChartNode(ws, id), onSuccess: set, onError }),
  };
}

// ---- Office ----

export const useOffice = (ws: string) =>
  useQuery({ queryKey: qk.office(ws), queryFn: () => getWorkspaceOffice(ws), enabled: !!ws });

export const useFloor = (ws: string, floorId: string | null) =>
  useQuery({ queryKey: qk.officeFloor(ws, floorId ?? ""), queryFn: () => getWorkspaceOfficeFloor(ws, floorId!), enabled: !!ws && !!floorId });

export function useOfficeMutations(ws: string) {
  const qc = useQueryClient();
  const toast = useToast();
  const refresh = () => qc.invalidateQueries({ queryKey: qk.office(ws) });
  const onError = (e: unknown) => toast.error(e);
  const putFloor = (f: FloorDetailResponse) => {
    qc.setQueryData(qk.officeFloor(ws, f.id), f);
    refresh();
  };
  return {
    createBuilding: useMutation({ mutationFn: (name: string) => postWorkspaceOfficeBuildings(ws, { name }), onSuccess: refresh, onError }),
    renameBuilding: useMutation({ mutationFn: (v: { id: string; name: string }) => patchWorkspaceOfficeBuilding(ws, v.id, { name: v.name }), onSuccess: refresh, onError }),
    deleteBuilding: useMutation({ mutationFn: (id: string) => deleteWorkspaceOfficeBuilding(ws, id), onSuccess: refresh, onError }),
    createFloor: useMutation({ mutationFn: (body: CreateFloorRequest) => postWorkspaceOfficeFloors(ws, body), onSuccess: putFloor, onError }),
    updateFloor: useMutation({ mutationFn: (v: { id: string; body: UpdateFloorRequest }) => patchWorkspaceOfficeFloor(ws, v.id, v.body), onSuccess: putFloor, onError }),
    deleteFloor: useMutation({ mutationFn: (id: string) => deleteWorkspaceOfficeFloor(ws, id), onSuccess: refresh, onError }),
  };
}

/** Seat changes update the overview and the floor caches at once, then confirm with the server. */
export function useSeatMutations(ws: string) {
  const qc = useQueryClient();
  const toast = useToast();
  const patchCaches = (userId: string, seat: SeatResponse | null) => {
    qc.setQueryData<OfficeResponse>(qk.office(ws), (o) => o && { ...o, seats: [...o.seats.filter((s) => s.userId !== userId), ...(seat ? [seat] : [])] });
    qc.setQueriesData<FloorDetailResponse>({ queryKey: [...qk.office(ws), "floor"] }, (f) =>
      f && { ...f, seats: [...f.seats.filter((s) => s.userId !== userId), ...(seat && seat.floorId === f.id ? [seat] : [])] },
    );
  };
  const snapshot = () => ({
    office: qc.getQueryData<OfficeResponse>(qk.office(ws)),
    floors: qc.getQueriesData<FloorDetailResponse>({ queryKey: [...qk.office(ws), "floor"] }),
  });
  const restore = (s: ReturnType<typeof snapshot> | undefined, e: unknown) => {
    toast.error(e);
    if (!s) return;
    qc.setQueryData(qk.office(ws), s.office);
    for (const [key, data] of s.floors) qc.setQueryData(key, data);
  };
  return {
    seat: useMutation({
      mutationFn: (v: { userId: string; floorId: string; x: number; y: number; itemId?: string }) =>
        putWorkspaceOfficeSeat(ws, v.userId, { floorId: v.floorId, x: v.x, y: v.y, itemId: v.itemId }),
      onMutate: (v) => {
        const snap = snapshot();
        patchCaches(v.userId, { userId: v.userId, floorId: v.floorId, x: v.x, y: v.y, itemId: v.itemId, updatedAt: new Date().toISOString() });
        return snap;
      },
      onSuccess: (seat) => patchCaches(seat.userId, seat),
      onError: (e, _v, snap) => restore(snap, e),
    }),
    unseat: useMutation({
      mutationFn: (userId: string) => deleteWorkspaceOfficeSeat(ws, userId),
      onMutate: (userId) => {
        const snap = snapshot();
        patchCaches(userId, null);
        return snap;
      },
      onError: (e, _v, snap) => restore(snap, e),
    }),
  };
}
