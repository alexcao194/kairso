import { requestBlob } from "@/lib/api/http";
import { triggerDownload } from "@/lib/download";

const fileLabel = (month: string) => month.replace("/", "-");

export async function exportOneKpiExcel(workspaceId: string, month: string, memberId: string, alias?: string, adjusted = false) {
  const blob = await requestBlob("GET", `/v1/workspaces/${workspaceId}/kpi/export`, { query: { month, memberId, adjusted: adjusted || undefined } });
  triggerDownload(blob, `KPI_${alias || memberId}_${fileLabel(month)}.xlsx`);
}

export async function exportGroupKpiExcel(workspaceId: string, month: string, adjusted = false) {
  const blob = await requestBlob("GET", `/v1/workspaces/${workspaceId}/kpi/export`, { query: { month, adjusted: adjusted || undefined } });
  triggerDownload(blob, `KPI_${fileLabel(month)}.xlsx`);
}

/** One member's sheet, or every sheet the caller may see. wet leaves the signature boxes empty. */
export async function exportKpiPdf(workspaceId: string, month: string, one?: { memberId: string; alias?: string; wet?: boolean }, adjusted = false) {
  const blob = await requestBlob("GET", `/v1/workspaces/${workspaceId}/kpi/pdf`, { query: { month, memberId: one?.memberId, sign: one?.wet ? "wet" : undefined, adjusted: adjusted || undefined } });
  triggerDownload(blob, one ? `KPI_${one.alias || one.memberId}_${fileLabel(month)}.pdf` : `KPI_${fileLabel(month)}.pdf`);
}
