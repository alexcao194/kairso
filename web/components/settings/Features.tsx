"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { patchWorkspace } from "@/lib/api/endpoints";
import type { UpdateWorkspaceRequest } from "@/lib/api/schema";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useToast } from "@/lib/toast/ToastProvider";
import { Switch } from "@/components/ui/form";
import { useT } from "@/lib/i18n";

/** Optional features of a workspace. */
export function FeaturesCard() {
  const { workspaceId, can, kpiOn, payrollOn } = useWorkspace();
  const toast = useToast();
  const qc = useQueryClient();
  const t = useT();
  const save = useMutation({
    mutationFn: (b: UpdateWorkspaceRequest) => patchWorkspace(workspaceId, b),
    // Most screens change with a feature: refresh them all.
    onSuccess: async () => { await qc.invalidateQueries({ queryKey: ["workspaces"] }); qc.invalidateQueries(); toast.success(t.ops.saved); },
    onError: (e) => toast.error(e),
  });
  const disabled = !can("workspace.settings") || save.isPending;
  return (
    <section aria-labelledby="features-h" className="py-2">
      <h2 id="features-h" className="mb-3 text-[15px] font-semibold">{t.ops.features}</h2>
      <div className="flex max-w-[480px] flex-col gap-3 text-[14px]">
        <div className="flex items-center justify-between gap-4">
          <span className="text-ink">KPI</span>
          <Switch label="KPI" checked={kpiOn} disabled={disabled} onChange={(v) => save.mutate({ kpiEnabled: v })} />
        </div>
        <div className="flex items-center justify-between gap-4">
          <span>
            <span className="block text-ink">{t.payroll.title}</span>
            <span className="block text-[13px] text-ink-muted">{t.ops.payrollNeedsKpi}</span>
          </span>
          <Switch label={t.payroll.title} checked={payrollOn} disabled={disabled} onChange={(v) => save.mutate({ payrollEnabled: v })} />
        </div>
      </div>
    </section>
  );
}
