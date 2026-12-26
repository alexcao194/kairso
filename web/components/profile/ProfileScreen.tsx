"use client";

import { useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { getWorkspaceMemberProfile } from "@/lib/api/endpoints";
import { ApiError } from "@/lib/api/http";
import type { MemberProfileResponse } from "@/lib/api/schema";
import { useAuth } from "@/lib/auth/AuthContext";
import { fmtDate, monthKey } from "@/lib/domain/format";
import { ROLE_LABEL } from "@/lib/domain/permissions";
import { rolesByMember, useCustomRoles } from "@/lib/hooks/org";
import { useMemberBankAccounts } from "@/lib/hooks/payroll";
import { useT } from "@/lib/i18n";
import { qk } from "@/lib/query/keys";
import { useToast } from "@/lib/toast/ToastProvider";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { IconCopy, IconEdit, IconUser, IconWallet } from "@/components/icons";
import { RoleChips } from "@/components/org/RoleChips";
import { MonthNav } from "@/components/kairso/MonthNav";
import { AccountLine, BankAccounts } from "@/components/payroll/BankAccounts";
import { MyPay } from "@/components/payroll/MyPay";
import { Breadcrumb } from "@/components/shell/Breadcrumb";
import { TopBar, TopBarSpacer } from "@/components/shell/TopBar";
import { Avatar } from "@/components/ui/Avatar";
import { Button, IconButton } from "@/components/ui/Button";
import { Badge, EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { PasswordSection } from "./PasswordSection";
import { ProfileForm } from "./ProfileForm";
import { ProfileMenu } from "./ProfileMenu";

type Profile = Omit<MemberProfileResponse, "role"> & { role?: MemberProfileResponse["role"] | null };

const CARD = "rounded-xl border border-line bg-surface shadow-sm";

/** A member's profile. One's own is editable and has the account menu beside it. */
export function ProfileScreen({ memberId }: { memberId?: string }) {
  const { user } = useAuth();
  const { workspaceId, role } = useWorkspace();
  const t = useT();
  const mine = !!user && (!memberId || memberId === user.id);
  const other = useQuery({
    queryKey: qk.memberProfile(workspaceId, memberId ?? ""),
    queryFn: () => getWorkspaceMemberProfile(workspaceId, memberId!),
    enabled: !!workspaceId && !!user && !!memberId && !mine,
    retry: (n, e) => !(e instanceof ApiError && e.status === 404) && n < 2,
  });
  const p: Profile | undefined = mine ? { ...user, userId: user.id, role } : other.data;
  const missing = (other.error instanceof ApiError && other.error.status === 404) || (!mine && !workspaceId);

  return (
    <>
      <TopBar><Breadcrumb items={[{ label: t.profilePage.title }, ...(p && !mine ? [{ label: p.name }] : [])]} /><TopBarSpacer /></TopBar>
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className={`mx-auto flex w-full flex-col gap-4 p-5 max-sm:p-3 ${mine ? "max-w-[1080px]" : "max-w-[760px]"}`}>
          {p ? (
            <>
              <Header p={p} />
              {mine ? (
                <div className="grid grid-cols-[264px_minmax(0,1fr)] items-start gap-4 max-md:grid-cols-1">
                  <ProfileMenu />
                  <div className="flex min-w-0 flex-col gap-4">
                    <Info p={p} editable />
                    {workspaceId && <OwnPay />}
                    {workspaceId && <BankAccounts />}
                    <PasswordSection />
                  </div>
                </div>
              ) : (
                <>
                  <Info p={p} />
                  <MemberAccounts memberId={p.userId} />
                </>
              )}
            </>
          ) : missing ? (
            <EmptyState icon={<IconUser size={28} />} title={t.profilePage.notFound} description={t.profilePage.notFoundDesc} />
          ) : other.isError ? (
            <ErrorState error={other.error} onRetry={() => other.refetch()} />
          ) : (
            <><Skeleton className="h-28" /><Skeleton className="h-56" /></>
          )}
        </div>
      </div>
    </>
  );
}

function Header({ p }: { p: Profile }) {
  const { workspaceId } = useWorkspace();
  const roles = useCustomRoles(workspaceId).data;
  return (
    <header className={`flex items-center gap-4 p-5 ${CARD}`}>
      <Avatar person={{ id: p.userId, name: p.name, avatar: p.avatar }} size="2xl" />
      <div className="min-w-0 flex-1">
        <h1 className="break-words text-[20px] font-bold leading-tight text-ink">{p.name}</h1>
        <p className="truncate text-[13px] text-ink-muted">@{p.alias}{p.nickname && ` · ${p.nickname}`}</p>
        <div className="mt-2 flex flex-wrap items-center gap-1.5">
          {p.role && <Badge>{ROLE_LABEL[p.role]}</Badge>}
          <RoleChips roles={roles} ids={rolesByMember(roles).get(p.userId)} max={6} />
        </div>
      </div>
    </header>
  );
}

function Info({ p, editable = false }: { p: Profile; editable?: boolean }) {
  const t = useT();
  const [editing, setEditing] = useState(false);
  const link = "text-accent-ink hover:underline";
  const rows: Array<[string, ReactNode]> = [
    ["Email", p.email && <a className={link} href={`mailto:${p.email}`}>{p.email}</a>],
    [t.profile.phone, p.phone && <a className={link} href={`tel:${p.phone.replace(/\s/g, "")}`}>{p.phone}</a>],
    [t.profile.birthday, p.birthday && fmtDate(p.birthday)],
    [t.profile.bio, p.bio && <span className="whitespace-pre-wrap">{p.bio}</span>],
  ];
  return (
    <section aria-labelledby="profile-info" className={CARD}>
      <div className="flex min-h-[52px] items-center gap-3 border-b border-line px-5 py-2.5">
        <h2 id="profile-info" className="flex-1 text-[14px] font-semibold">{t.profilePage.info}</h2>
        {editable && !editing && <Button size="sm" onClick={() => setEditing(true)}><IconEdit size={13} /> {t.common.edit}</Button>}
      </div>
      {editing ? (
        <div className="p-5"><ProfileForm onClose={() => setEditing(false)} /></div>
      ) : (
        <dl>
          {rows.map(([label, value]) => (
            <div key={label} className="grid grid-cols-[140px_minmax(0,1fr)] gap-3 border-b border-line-row px-5 py-2.5 text-[13px] last:border-b-0 max-sm:grid-cols-[104px_minmax(0,1fr)]">
              <dt className="text-ink-muted">{label}</dt>
              <dd className="min-w-0 break-words text-ink">{value || <span className="text-ink-faint">—</span>}</dd>
            </div>
          ))}
        </dl>
      )}
    </section>
  );
}

/** The signed-in person's own pay. Never shown on someone else's profile. */
function OwnPay() {
  const [month, setMonth] = useState(() => monthKey(new Date()));
  return (
    <div className="flex flex-col gap-2">
      <div className="flex justify-end"><MonthNav month={month} onChange={setMonth} /></div>
      <MyPay month={month} />
    </div>
  );
}

/** Someone else's bank accounts: read and copy only. */
function MemberAccounts({ memberId }: { memberId: string }) {
  const { workspaceId } = useWorkspace();
  const t = useT();
  const toast = useToast();
  const q = useMemberBankAccounts(workspaceId, memberId);
  const copy = async (n: string) => {
    try {
      await navigator.clipboard.writeText(n);
      toast.success(t.profilePage.accountCopied);
    } catch {
      window.prompt(t.profilePage.copyAccount(n), n);
    }
  };
  return (
    <section aria-labelledby="member-bank" className={CARD}>
      <h2 id="member-bank" className="border-b border-line px-5 py-3.5 text-[14px] font-semibold">{t.payroll.accounts}</h2>
      {q.isLoading && <div className="p-4"><Skeleton className="h-12" /></div>}
      {q.isError && <ErrorState error={q.error} onRetry={() => q.refetch()} className="p-4" />}
      {q.data?.length === 0 && <EmptyState icon={<IconWallet size={26} />} title={t.payroll.noAccounts} className="py-8" />}
      <ul>
        {(q.data ?? []).map((a) => (
          <li key={a.id} className="flex items-center gap-2 border-b border-line-row px-5 py-3 last:border-b-0">
            <AccountLine a={a} />
            <IconButton label={t.profilePage.copyAccount(a.accountNumber)} variant="ghost" size="sm" onClick={() => copy(a.accountNumber)}><IconCopy size={14} /></IconButton>
          </li>
        ))}
      </ul>
    </section>
  );
}
