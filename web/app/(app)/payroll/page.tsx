"use client";

import { monthKey } from "@/lib/domain/format";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { MonthNav } from "@/components/kairso/MonthNav";
import { BankAccounts } from "@/components/payroll/BankAccounts";
import { MyPay } from "@/components/payroll/MyPay";
import { PayrollTable } from "@/components/payroll/PayrollTable";
import { Breadcrumb } from "@/components/shell/Breadcrumb";
import { TopBar, TopBarSpacer } from "@/components/shell/TopBar";
import { Tabs } from "@/components/ui/Tabs";
import { useT } from "@/lib/i18n";

export default function PayrollPage() {
  const { can } = useWorkspace();
  const t = useT().payroll;
  const manager = can("payroll.manage");
  const [tab, setTab] = useUrlState("tab", manager ? "company" : "mine");
  const [month, setMonth] = useUrlState("month", monthKey(new Date()));
  const company = manager && tab === "company";
  return (
    <>
      <TopBar><Breadcrumb items={[{ label: t.title }]} /><TopBarSpacer /><MonthNav month={month} onChange={setMonth} /></TopBar>
      {manager && <Tabs label={t.title} value={company ? "company" : "mine"} onChange={setTab} className="bg-surface px-3" tabs={[{ value: "company", label: t.company }, { value: "mine", label: t.mine }]} />}
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className={`mx-auto flex w-full flex-col gap-4 p-5 max-sm:p-3 ${company ? "max-w-[1400px]" : "max-w-[860px]"}`}>
          {company ? <PayrollTable month={month} /> : <><MyPay month={month} /><BankAccounts /></>}
        </div>
      </div>
    </>
  );
}
