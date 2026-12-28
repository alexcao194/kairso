"use client";

import { useQuery } from "@tanstack/react-query";
import { getWorkspacePermissions } from "@/lib/api/endpoints";
import { monthKey } from "@/lib/domain/format";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { qk } from "@/lib/query/keys";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { IconLock } from "@/components/icons";
import { MonthNav } from "@/components/kairso/MonthNav";
import { PayrollTable } from "@/components/payroll/PayrollTable";
import { Breadcrumb } from "@/components/shell/Breadcrumb";
import { TopBar, TopBarSpacer } from "@/components/shell/TopBar";
import { EmptyState } from "@/components/ui/feedback";
import { useT } from "@/lib/i18n";

/** The company's payroll, only for people with payroll.manage. One's own pay is on one's profile. */
export default function PayrollPage() {
  const { workspaceId, workspace, payrollOn, can } = useWorkspace();
  const tr = useT();
  const t = tr.payroll;
  const [month, setMonth] = useUrlState("month", monthKey(new Date()));
  // Same query as WorkspaceContext: until it answers, `can` only knows the role's defaults.
  const perms = useQuery({ queryKey: qk.permissions(workspaceId), queryFn: () => getWorkspacePermissions(workspaceId), enabled: !!workspaceId });
  if (!can("payroll.manage")) {
    return (
      <>
        <TopBar><Breadcrumb items={[{ label: t.title }]} /><TopBarSpacer /></TopBar>
        {!perms.isLoading && <EmptyState className="flex-1" icon={<IconLock size={28} />} title={t.title} description={workspace && !payrollOn ? tr.ops.featureOff : t.confidential} />}
      </>
    );
  }
  return (
    <>
      <TopBar><Breadcrumb items={[{ label: t.title }]} /><TopBarSpacer /><MonthNav month={month} onChange={setMonth} /></TopBar>
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto flex w-full max-w-[1400px] flex-col gap-4 p-5 max-sm:p-3">
          <PayrollTable month={month} />
        </div>
      </div>
    </>
  );
}
