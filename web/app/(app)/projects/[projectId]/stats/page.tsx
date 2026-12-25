"use client";

import { use } from "react";
import { monthKey } from "@/lib/domain/format";
import { useProjectModules } from "@/lib/hooks/tasks";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { MonthDashboard } from "@/components/dashboard/MonthDashboard";
import { MonthNav } from "@/components/kairso/MonthNav";
import { Select } from "@/components/ui/form";
import { useT, tr } from "@/lib/i18n";

export default function ProjectStatsPage({ params }: { params: Promise<{ projectId: string }> }) {
  const { projectId } = use(params);
  const { workspaceId } = useWorkspace();
  const t = useT();
  const [picked, setMonth] = useUrlState("month", monthKey(new Date()));
  // Old links may still carry month=all.
  const month = /^\d{4}-\d{2}$/.test(picked) ? picked : monthKey(new Date());
  const [moduleId, setModuleId] = useUrlState("moduleId", "");
  const modules = useProjectModules(workspaceId, projectId);

  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
      <div className="flex h-toolbar shrink-0 items-center gap-2 border-b border-line bg-surface px-4">
        <MonthNav month={month} onChange={setMonth} />
        <Select small aria-label={tr().system.words.module} className="w-48" value={moduleId} onChange={(e) => setModuleId(e.target.value || null)}>
          <option value="">{t.projStats.allModules}</option>
          {(modules.data ?? []).map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
        </Select>
      </div>
      <div className="mx-auto w-full max-w-[1280px] p-5 max-sm:p-3">
        <MonthDashboard params={{ month, projectId, moduleId: moduleId || undefined }} />
      </div>
    </div>
  );
}
