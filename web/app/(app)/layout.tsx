"use client";

import { Suspense, useEffect, useState, type ReactNode } from "react";
import { usePathname, useRouter } from "next/navigation";
import { useAuth } from "@/lib/auth/AuthContext";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { Sidebar } from "@/components/shell/Sidebar";
import { MobileNav } from "@/components/shell/MobileNav";
import { OfflineBanner } from "@/components/shell/OfflineBanner";
import { AnnouncementBanner } from "@/components/shell/AnnouncementBanner";
import { FestiveLayer, FestiveGarland } from "@/components/seasonal/FestiveLayer";
import { DialogProvider, useDialogs } from "@/components/dialogs/DialogProvider";
import { EmptyState, Skeleton } from "@/components/ui/feedback";
import { Button } from "@/components/ui/Button";
import { IconClose, IconFolder } from "@/components/icons";
import { useT } from "@/lib/i18n";
import { tr } from "@/lib/i18n";

const COLLAPSE_KEY = "kairso-sidebar-collapsed";

function Splash() {
  return (
    <div className="flex h-screen w-full items-center justify-center">
      <div className="flex flex-col items-center gap-3">
        <div className="flex size-10 animate-pulse items-center justify-center rounded-xl bg-accent text-base font-bold text-accent-on">K</div>
        <span className="text-xs font-medium text-ink-muted">{useT().shell.loadingApp}</span>
      </div>
    </div>
  );
}

function NoWorkspace() {
  const { openCreateWorkspace } = useDialogs();
  const t = useT();
  return (
    <EmptyState
      className="flex-1"
      icon={<IconFolder size={28} />}
      title={t.shell.noWorkspaceTitle}
      description={t.shell.noWorkspaceDesc}
      action={<Button variant="primary" onClick={openCreateWorkspace}>{t.shell.createWorkspace}</Button>}
    />
  );
}

function Shell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const { workspaceId, isLoading } = useWorkspace();
  const [collapsed, setCollapsed] = useState(false);
  const [drawer, setDrawer] = useState(false);

  useEffect(() => {
    try {
      setCollapsed(localStorage.getItem(COLLAPSE_KEY) === "1");
    } catch {
      /* bỏ qua */
    }
  }, []);
  useEffect(() => setDrawer(false), [pathname]);

  const toggle = () =>
    setCollapsed((c) => {
      try {
        localStorage.setItem(COLLAPSE_KEY, c ? "0" : "1");
      } catch {
        /* bỏ qua */
      }
      return !c;
    });

  return (
    <div className="flex h-dvh overflow-hidden">
      <div className="max-sm:hidden">
        <Sidebar collapsed={collapsed} onToggleCollapse={toggle} />
      </div>

      {drawer && (
        <div className="fixed inset-0 z-40 sm:hidden" role="dialog" aria-modal="true" aria-label={tr().system.words.menu}>
          <button type="button" aria-label={tr().ui.closeMenu} className="absolute inset-0 bg-[var(--scrim)]" onClick={() => setDrawer(false)} />
          <div className="relative h-full w-[300px] max-w-[86vw]">
            <Sidebar onNavigate={() => setDrawer(false)} />
            <button
              type="button"
              aria-label={tr().ui.closeMenu}
              onClick={() => setDrawer(false)}
              className="absolute -right-11 top-2 flex size-9 items-center justify-center rounded-full bg-surface text-ink shadow-md"
            >
              <IconClose size={16} />
            </button>
          </div>
        </div>
      )}

      <main className="relative flex min-w-0 flex-1 flex-col overflow-hidden pb-[60px] sm:pb-0">
        <FestiveGarland />
        <OfflineBanner />
        <AnnouncementBanner />
        {isLoading ? (
          <div className="flex flex-col gap-3 p-6">
            <Skeleton className="h-6 w-48" />
            <Skeleton className="h-[58px] w-full" />
            <Skeleton className="h-[240px] w-full" />
          </div>
        ) : !workspaceId && !pathname.startsWith("/admin") && !pathname.startsWith("/profile") ? (
          <NoWorkspace />
        ) : (
          <Suspense fallback={<div className="p-6"><Skeleton className="h-6 w-48" /></div>}>{children}</Suspense>
        )}
      </main>
      <MobileNav onMenu={() => setDrawer(true)} />
      <FestiveLayer />
    </div>
  );
}

export default function AppLayout({ children }: { children: ReactNode }) {
  const { token, isLoading } = useAuth();
  const router = useRouter();

  useEffect(() => {
    if (!isLoading && !token) router.replace("/login");
  }, [token, isLoading, router]);

  if (isLoading && !token) return <Splash />;
  if (!token) return null;

  return (
    <DialogProvider>
      <Shell>{children}</Shell>
    </DialogProvider>
  );
}
