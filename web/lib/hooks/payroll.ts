"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import * as api from "@/lib/api/endpoints";
import type { PayrollUpdateSettingsRequest, SaveBankAccountRequest } from "@/lib/api/schema";
import { requestBlob } from "@/lib/api/http";
import { triggerDownload } from "@/lib/download";
import { qk } from "@/lib/query/keys";

/** Everyone's pay of a month; needs payroll.manage. */
export const usePayroll = (ws: string, month: string) =>
  useQuery({ queryKey: qk.payroll(ws, "month", { month }), queryFn: () => api.getWorkspacePayroll(ws, { month }), enabled: !!ws, placeholderData: keepPreviousData });
export const useMyPay = (ws: string, month: string) =>
  useQuery({ queryKey: qk.payroll(ws, "me", { month }), queryFn: () => api.getWorkspacePayrollMe(ws, { month }), enabled: !!ws, placeholderData: keepPreviousData });
export const useBankAccounts = (ws: string) =>
  useQuery({ queryKey: qk.payroll(ws, "accounts"), queryFn: () => api.getWorkspaceBankAccounts(ws), enabled: !!ws });
export const useMemberBankAccounts = (ws: string, memberId: string) =>
  useQuery({ queryKey: qk.payroll(ws, "accounts", { memberId }), queryFn: () => api.getWorkspacePayrollMemberBankAccounts(ws, memberId), enabled: !!ws });
export const useSalaries = (ws: string, memberId: string) =>
  useQuery({ queryKey: qk.payroll(ws, "salaries", { memberId }), queryFn: () => api.getWorkspacePayrollMemberSalaries(ws, memberId), enabled: !!ws });

export function usePayrollMutations(ws: string) {
  const qc = useQueryClient();
  const onSuccess = () => qc.invalidateQueries({ queryKey: ["payroll"] });
  return {
    saveSettings: useMutation({ mutationFn: (b: PayrollUpdateSettingsRequest) => api.putWorkspacePayrollSettings(ws, b), onSuccess }),
    setSalary: useMutation({ mutationFn: (v: { memberId: string; fromMonth: string; amount: number }) => api.putWorkspacePayrollMemberSalaries(ws, v.memberId, { fromMonth: v.fromMonth, amount: v.amount }), onSuccess }),
    deleteSalary: useMutation({ mutationFn: (v: { memberId: string; fromMonth: string }) => api.deleteWorkspacePayrollMemberSalary(ws, v.memberId, v.fromMonth), onSuccess }),
    setNote: useMutation({ mutationFn: (v: { memberId: string; month: string; note: string }) => api.putWorkspacePayrollMemberNote(ws, v.memberId, { month: v.month, note: v.note }), onSuccess }),
    saveAccount: useMutation({ mutationFn: (v: { id?: string; body: SaveBankAccountRequest }) => (v.id ? api.putWorkspaceBankAccount(ws, v.id, v.body) : api.postWorkspaceBankAccounts(ws, v.body)), onSuccess }),
    deleteAccount: useMutation({ mutationFn: (id: string) => api.deleteWorkspaceBankAccount(ws, id), onSuccess }),
  };
}

export async function exportPayroll(ws: string, month: string, memberIds?: string[]) {
  const blob = await requestBlob("GET", `/v1/workspaces/${ws}/payroll/export`, { query: { month, memberIds: memberIds?.join(",") } });
  triggerDownload(blob, `Luong_CTV_thang_${month.slice(5)}_${month.slice(0, 4)}.xlsx`);
}
