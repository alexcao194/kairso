"use client";

import { useInstance } from "@/lib/hooks/instance";
import { useUrlState, useSetUrlParams } from "@/lib/hooks/useUrlState";
import { useT } from "@/lib/i18n";
import { TopBar, TopBarSpacer } from "@/components/shell/TopBar";
import { Breadcrumb } from "@/components/shell/Breadcrumb";
import { Tabs } from "@/components/ui/Tabs";
import { EmptyState, Skeleton } from "@/components/ui/feedback";
import { IconSettings } from "@/components/icons";
import { AdminOverview } from "./Overview";
import { AdminUsers } from "./Users";
import { AdminWorkspaces } from "./Workspaces";
import { AdminAudit, AdminSystem } from "./System";
import { AdminSettings } from "./Settings";
import { AdminFleet } from "./Fleet";

type Tab = "overview" | "fleet" | "users" | "workspaces" | "system" | "settings" | "audit";
const TABS: Tab[] = ["overview", "fleet", "users", "workspaces", "system", "settings", "audit"];

export function AdminConsole() {
  const t = useT().instanceAdmin;
  const inst = useInstance();
  const [raw] = useUrlState("tab", "overview");
  const setParams = useSetUrlParams();
  // The instance count only exists on the project's telemetry collector, for ADMIN_EMAILS admins.
  const tabs = TABS.filter((v) => v !== "fleet" || inst.data?.fleet);
  const tab = (tabs.includes(raw as Tab) ? raw : "overview") as Tab;

  const label: Record<Tab, string> = {
    overview: t.tabOverview,
    fleet: t.tabFleet,
    users: t.tabUsers,
    workspaces: t.tabWorkspaces,
    system: t.tabSystem,
    settings: t.tabSettings,
    audit: t.tabAudit,
  };

  return (
    <>
      <TopBar>
        <Breadcrumb items={[{ label: t.title }]} />
        <TopBarSpacer />
        {inst.data && <span className="truncate text-[12px] text-ink-faint">{inst.data.name} · {inst.data.version}</span>}
      </TopBar>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {inst.isLoading ? (
          <div className="p-6"><Skeleton className="h-[240px] w-full" /></div>
        ) : !inst.data?.isAdmin ? (
          <EmptyState className="flex-1" icon={<IconSettings size={28} />} title={t.notAdmin} />
        ) : (
          <div className="mx-auto flex max-w-[1200px] flex-col gap-4 px-4 py-4 sm:px-6">
            {/* Changing tab drops the other tabs' filters (q, status, user) from the URL. */}
            <Tabs<Tab>
              label={t.title}
              value={tab}
              onChange={(v) => setParams({ tab: v === "overview" ? null : v, q: null, status: null, user: null })}
              tabs={tabs.map((v) => ({ value: v, label: label[v] }))}
            />
            {tab === "overview" && <AdminOverview />}
            {tab === "fleet" && <AdminFleet />}
            {tab === "users" && <AdminUsers />}
            {tab === "workspaces" && <AdminWorkspaces />}
            {tab === "system" && <AdminSystem />}
            {tab === "settings" && <AdminSettings />}
            {tab === "audit" && <AdminAudit />}
          </div>
        )}
      </div>
    </>
  );
}
