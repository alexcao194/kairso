"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, type ReactNode } from "react";
import { useAuth } from "@/lib/auth/AuthContext";
import { hueVars, type Hue } from "@/lib/domain/hue";
import { useInstance } from "@/lib/hooks/instance";
import { useT } from "@/lib/i18n";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { IconBell, IconBulb, IconChevronRight, IconLock, IconLogout, IconSnowflake, IconUser, IconWallet } from "@/components/icons";

export type ProfileTab = "info" | "pay" | "notifications" | "festive" | "whats-new";

const ROW = "flex h-10 shrink-0 items-center gap-2.5 whitespace-nowrap rounded-md px-2.5 text-left text-[14px] max-md:h-11";

/** The signed-in person's own pages. Workspace settings are in the sidebar, never here. */
export function useProfileTabs(): Array<{ value: ProfileTab; hue: Hue; icon: ReactNode; label: string }> {
  const { workspaceId } = useWorkspace();
  const t = useT();
  return [
    { value: "info", hue: "violet", icon: <IconUser size={17} />, label: t.profilePage.info },
    ...(workspaceId ? [{ value: "pay", hue: "green", icon: <IconWallet size={17} />, label: t.profilePage.pay } as const] : []),
    { value: "notifications", hue: "rose", icon: <IconBell size={17} />, label: t.settingsNav.items.notifications },
    { value: "festive", hue: "cyan", icon: <IconSnowflake size={17} />, label: t.festive.settings },
    { value: "whats-new", hue: "amber", icon: <IconBulb size={17} />, label: t.userMenu.whatsNew },
  ];
}

/** Pages of one's own profile: a list on wide screens, a scrolling row on phones. */
export function ProfileMenu({ current }: { current: ProfileTab }) {
  const t = useT();
  const nav = useRef<HTMLElement>(null);
  // On phones the row scrolls sideways: keep the open page's tab in view.
  useEffect(() => {
    nav.current?.querySelector('[aria-current="page"]')?.scrollIntoView({ block: "nearest", inline: "center" });
  }, [current]);
  return (
    <nav ref={nav} aria-label={t.profilePage.menu} className="flex min-w-0 flex-col gap-0.5 max-md:-mx-4 max-md:flex-row max-md:gap-1 max-md:overflow-x-auto max-md:px-4">
      {useProfileTabs().map((x) => {
        const active = x.value === current;
        return (
          <Link
            key={x.value}
            href={x.value === "info" ? "/profile" : `/profile?tab=${x.value}`}
            scroll={false}
            aria-current={active ? "page" : undefined}
            className={`${ROW} ${active ? "bg-accent-soft font-semibold text-accent-ink" : "text-ink-2 hover:bg-hover hover:text-ink"}`}
          >
            <span style={hueVars(x.hue)} className="shrink-0 text-(--hv)">{x.icon}</span>
            <span className="min-w-0 truncate">{x.label}</span>
          </Link>
        );
      })}
    </nav>
  );
}

/** Leaving one's profile: the instance admin console, and signing out. */
export function AccountActions() {
  const { logout } = useAuth();
  const router = useRouter();
  const t = useT();
  const isInstanceAdmin = !!useInstance().data?.isAdmin;
  return (
    <div className="flex flex-col gap-0.5 border-t border-line pt-3">
      {isInstanceAdmin && (
        <Link href="/admin" className={`${ROW} text-ink-2 hover:bg-hover hover:text-ink`}>
          <IconLock size={17} className="shrink-0 text-(--teal-vivid)" />
          <span className="min-w-0 flex-1 truncate">{t.instanceAdmin.menu}</span>
          <IconChevronRight size={13} className="shrink-0 text-ink-faint" />
        </Link>
      )}
      <button
        type="button"
        onClick={async () => {
          await logout();
          router.replace("/login");
        }}
        className={`${ROW} text-danger hover:bg-danger-bg`}
      >
        <IconLogout size={17} className="shrink-0" />
        {t.userMenu.logout}
      </button>
    </div>
  );
}
