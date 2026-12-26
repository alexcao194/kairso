"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useAuth } from "@/lib/auth/AuthContext";
import { useT } from "@/lib/i18n";
import { Avatar } from "@/components/ui/Avatar";

/** The signed-in person at the foot of the sidebar: opens their profile, where the account menu is. */
export function UserMenu({ collapsed, onNavigate }: { collapsed?: boolean; onNavigate?: () => void }) {
  const { user } = useAuth();
  const pathname = usePathname();
  const t = useT();
  const active = pathname === "/profile" || pathname === `/profile/${user?.id}`;
  return (
    <Link
      href="/profile"
      onClick={onNavigate}
      aria-label={t.profilePage.title}
      aria-current={active ? "page" : undefined}
      className={`flex min-w-0 flex-1 items-center rounded-md p-1 ${active ? "bg-accent-soft" : "hover:bg-hover"} ${collapsed ? "justify-center" : "gap-2"}`}
    >
      <Avatar person={{ id: user?.id, name: user?.name, avatar: user?.avatar }} size="md" />
      {!collapsed && (
        <span className="flex min-w-0 flex-1 flex-col leading-tight">
          <span className="truncate text-[12.5px] font-medium text-ink">{user?.name ?? t.userMenu.userFallback}</span>
          <span className="truncate text-[10.5px] text-ink-faint">{user?.email ?? `@${user?.alias ?? ""}`}</span>
        </span>
      )}
    </Link>
  );
}
