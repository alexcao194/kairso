"use client";

import { TopBar, TopBarDivider, TopBarSpacer } from "@/components/shell/TopBar";
import { Breadcrumb } from "@/components/shell/Breadcrumb";
import { ViewTabs } from "@/components/shell/ViewTabs";
import { tr } from "@/lib/i18n";

/** Top bar of the organization pages: org chart and office map. */
export function OrgTopBar() {
  const t = tr().org;
  return (
    <TopBar>
      <Breadcrumb items={[{ label: t.nav }]} />
      <TopBarDivider />
      <ViewTabs tabs={[{ href: "/org", label: t.chartTab }, { href: "/org/office", label: t.officeTab }]} />
      <TopBarSpacer />
    </TopBar>
  );
}
