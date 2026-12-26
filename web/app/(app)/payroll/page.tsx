"use client";

import { useQuery } from "@tanstack/react-query";
import { getWorkspacePermissions } from "@/lib/api/endpoints";
import { monthKey } from "@/lib/domain/format";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { qk } from "@/lib/query/keys";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { IconLock } from "@/components/icons";
import { MonthNav } from "@/components/kairso/MonthNav";
import { MyPay } from "@/components/payroll/MyPay";
import { PayrollTable } from "@/components/payroll/PayrollTable";
import { Breadcrumb } from "@/components/shell/Breadcrumb";
import { TopBar, TopBarSpacer } from "@/components/shell/TopBar";
import { EmptyState } from "@/components/ui/feedback";
import { Tabs } from "@/components/ui/Tabs";
import { useT } from "@/lib/i18n";

/** Only for people with payroll.manage. Bank accounts are on each member's profile. */
export default function PayrollPage() {
  const { workspaceId, can } = useWorkspace();
  const t = useT().payroll;
  const [tab, setTab] = useUrlState("tab", "company");
  const [month, setMonth] = useUrlState("month", monthKey(new Date()));
  // Same query as WorkspaceContext: until it answers, `can` only knows the role's defaults.
  const perms = useQuery({ queryKey: qk.permissions(workspaceId), queryFn: () => getWorkspacePermissions(workspaceId), enabled: !!workspaceId });
  const company = tab !== "mine";
  if (!can("payroll.manage")) {
    return (
      <>
        <TopBar><Breadcrumb items={[{ label: t.title }]} /><TopBarSpacer /></TopBar>
        {!perms.isLoading && <EmptyState className="flex-1" icon={<IconLock size={28} />} title={t.title} description={t.confidential} />}
      </>
    );
  }
  return (
    <>
      <TopBar><Breadcrumb items={[{ label: t.title }]} /><TopBarSpacer /><MonthNav month={month} onChange={setMonth} /></TopBar>
      <Tabs label={t.title} value={company ? "company" : "mine"} onChange={setTab} className="bg-surface px-3" tabs={[{ value: "company", label: t.company }, { value: "mine", label: t.mine }]} />
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className={`mx-auto flex w-full flex-col gap-4 p-5 max-sm:p-3 ${company ? "max-w-[1400px]" : "max-w-[860px]"}`}>
          {company ? <PayrollTable month={month} /> : <MyPay month={month} />}
        </div>
      </div>
    </>
  );
}
