"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import { useAuth } from "@/lib/auth/AuthContext";
import { useAuthMethods } from "@/lib/auth/methods";
import type { Hue } from "@/lib/domain/hue";
import { disablePush, enablePush } from "@/lib/firebase/messaging";
import { useInstance } from "@/lib/hooks/instance";
import { useLocale, useT } from "@/lib/i18n";
import { useToast } from "@/lib/toast/ToastProvider";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { IconBell, IconBulb, IconChevronRight, IconLock, IconLogout, IconSettings, IconSnowflake, IconUsers } from "@/components/icons";
import { Switch } from "@/components/ui/form";
import { IconTile } from "@/components/ui/IconTile";

const PUSH_TOKEN_KEY = "kairso-push-token";
const ROW = "flex h-10 w-full items-center gap-2.5 rounded-lg px-2 text-left text-[13px] max-md:h-11";

function usePush() {
  const { lang } = useLocale();
  const t = useT().settings;
  const toast = useToast();
  const [on, setOn] = useState(false);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    try {
      setOn(!!localStorage.getItem(PUSH_TOKEN_KEY) && typeof Notification !== "undefined" && Notification.permission === "granted");
    } catch {
      /* storage blocked */
    }
  }, []);
  const set = async (next: boolean) => {
    setBusy(true);
    try {
      if (!next) {
        await disablePush();
        setOn(false);
        toast.info(t.pushDisabled);
        return;
      }
      const result = await enablePush(lang);
      if (result === "enabled") {
        setOn(true);
        toast.success(t.pushEnabled);
      } else {
        toast.error(result === "blocked" ? t.pushBlocked : result === "no-vapid" ? t.pushNoVapid : t.pushUnsupported);
      }
    } catch (e) {
      toast.error(e);
    } finally {
      setBusy(false);
    }
  };
  return { on, busy, set };
}

function Item({ href, hue, icon, label }: { href: string; hue: Hue; icon: ReactNode; label: string }) {
  return (
    <Link href={href} className={`${ROW} text-ink-2 hover:bg-hover hover:text-ink`}>
      <IconTile hue={hue} size={26}>{icon}</IconTile>
      <span className="min-w-0 flex-1 truncate">{label}</span>
      <IconChevronRight size={13} className="shrink-0 text-ink-faint" />
    </Link>
  );
}

/** Account and settings shortcuts, beside the signed-in person's own profile. */
export function ProfileMenu() {
  const { logout } = useAuth();
  const { workspace } = useWorkspace();
  const router = useRouter();
  const t = useT();
  const push = usePush();
  const canPush = !!useAuthMethods().data?.firebase;
  const isInstanceAdmin = !!useInstance().data?.isAdmin;

  return (
    <nav aria-label={t.profilePage.menu} className="flex flex-col gap-0.5 rounded-xl border border-line bg-surface p-2 shadow-sm">
      {canPush && (
        <div className={`${ROW} text-ink-2`}>
          <IconTile hue="rose" size={26}><IconBell size={14} /></IconTile>
          <span className="min-w-0 flex-1 truncate">{t.profilePage.push}</span>
          <Switch label={t.profilePage.push} checked={push.on} disabled={push.busy} onChange={push.set} />
        </div>
      )}
      {workspace && (
        <>
          <Item href="/settings/workspace" hue="blue" icon={<IconSettings size={14} />} label={t.system.settingsOf(workspace.name)} />
          <Item href="/settings/members" hue="violet" icon={<IconUsers size={14} />} label={t.userMenu.members} />
          <Item href="/settings/whats-new" hue="amber" icon={<IconBulb size={14} />} label={t.userMenu.whatsNew} />
          <Item href="/settings/festive" hue="cyan" icon={<IconSnowflake size={14} />} label={t.festive.settings} />
        </>
      )}
      {isInstanceAdmin && <Item href="/admin" hue="teal" icon={<IconLock size={14} />} label={t.instanceAdmin.menu} />}
      <button
        type="button"
        onClick={async () => {
          await logout();
          router.replace("/login");
        }}
        className={`${ROW} mt-1.5 text-danger hover:bg-danger-bg`}
      >
        <span className="flex size-[26px] shrink-0 items-center justify-center rounded-lg bg-danger-bg"><IconLogout size={14} /></span>
        {t.userMenu.logout}
      </button>
    </nav>
  );
}
