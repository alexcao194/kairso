"use client";

import { Ornament } from "@/components/seasonal/Ornament";
import { Pile, Veil } from "@/components/seasonal/Cover";
import { HeroMusic, HeroMusicToggle } from "@/components/seasonal/HeroMusic";
import { useFestiveMusicState } from "@/lib/music/useFestiveMusic";
import { credit } from "@/lib/music/scores";
import { useFestiveTheme } from "@/lib/hooks/festive";
import { useMemo } from "react";
import Link from "next/link";
import { useQueries } from "@tanstack/react-query";
import { getWorkspaceProjectFeedbackSummary } from "@/lib/api/endpoints";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useAuth } from "@/lib/auth/AuthContext";
import { qk } from "@/lib/query/keys";
import { isDueToday, isOverdue, localDateKey } from "@/lib/domain/task";
import { localizedNotification, notificationHref, notificationKind, KIND_HUE, type NotificationKind } from "@/lib/domain/notification";
import { hueVars } from "@/lib/domain/hue";
import { fmtDate, fmtRelative, projectColor, startOfWeek } from "@/lib/domain/format";
import { dateLocale, useLocale, useT } from "@/lib/i18n";
import { useMyTasks, useNotifications, useProjectOverviews, useWorkspaceHistory } from "@/lib/hooks/workspaceData";
import { useCheckRequests, useMyCalendar, usePendingSchedules } from "@/lib/hooks/attendance";
import { TopBar, TopBarSpacer } from "@/components/shell/TopBar";
import { Breadcrumb } from "@/components/shell/Breadcrumb";
import { Button } from "@/components/ui/Button";
import { Avatar } from "@/components/ui/Avatar";
import { EmptyState, Skeleton } from "@/components/ui/feedback";
import { MonthDashboard } from "@/components/dashboard/MonthDashboard";
import { MonthNav } from "@/components/kairso/MonthNav";
import { SegmentedControl } from "@/components/ui/form";
import { Tabs } from "@/components/ui/Tabs";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { MetricStrip } from "@/components/kairso/MetricStrip";
import { PriorityTag } from "@/components/kairso/PriorityTag";
import { ResourcePanel } from "@/components/kairso/ResourcePanel";
import { useDialogs } from "@/components/dialogs/DialogProvider";
import { IconAlert, IconCheckSquare, IconCircleCheck, IconClock, IconFolder, IconPlus, IconZap, IconBell } from "@/components/icons";

interface Item {
  id: string;
  kind: "overdue" | "due" | "approval" | "feedback" | "attendance" | NotificationKind;
  code?: string;
  title: string;
  meta: string;
  href: string;
  action?: string;
  priority?: number;
}

export default function HomePage() {
  const { workspace, workspaceId, projects, memberById, can } = useWorkspace();
  const canManageAttendance = can("attendance.manage");
  const { user } = useAuth();
  const { openCreateTask, openCheckIn } = useDialogs();
  const today = localDateKey();
  // Whoever looks after the team opens on the month, everyone else on their own to-dos.
  const [view, setView] = useUrlState("view", can("attendance.view_all") ? "month" : "todo");
  const [month, setMonth] = useUrlState("month", today.slice(0, 7));
  const [scope, setScope] = useUrlState("scope", "all");
  const t = useT();
  const festive = useFestiveTheme();
  const music = useFestiveMusicState();
  const { lang } = useLocale();
  const kindText: Record<string, string> = { ...t.notif.kind, ...t.home.kind };

  const mine = useMyTasks(workspaceId);
  const notifs = useNotifications(workspaceId, 30);
  const overviews = useProjectOverviews(workspaceId, projects.map((p) => p.id));
  const history = useWorkspaceHistory(workspaceId);
  const calendar = useMyCalendar(workspaceId, today, today);
  const pendingSchedules = usePendingSchedules(workspaceId, canManageAttendance);
  const checkReqs = useCheckRequests(workspaceId, "all", "pending");
  const feedbackSummaries = useQueries({
    queries: (canManageAttendance ? projects : []).map((p) => ({
      queryKey: qk.feedbackSummary(workspaceId, p.id),
      queryFn: () => getWorkspaceProjectFeedbackSummary(workspaceId, p.id),
    })),
  });

  const tasks = useMemo(() => (mine.data ?? []).filter((t) => !t.archived), [mine.data]);
  const active = useMemo(() => tasks.filter((t) => t.status !== "done" && t.status !== "canceled"), [tasks]);
  const overdue = useMemo(() => active.filter(isOverdue), [active]);
  const weekStart = localDateKey(startOfWeek(new Date()));
  const doneThisWeek = tasks.filter((t) => t.status === "done" && localDateKey(new Date(t.firstCompletedAt ?? t.updatedAt)) >= weekStart);
  const sessions = calendar.data?.[0]?.sessions ?? [];
  const checkedIn = sessions.some((s) => s.checkIn);
  const checkedOut = sessions.some((s) => s.checkOut);

  const items = useMemo<Item[]>(() => {
    const out: Item[] = [];
    for (const x of overdue.slice(0, 8))
      out.push({ id: `o-${x.id}`, kind: "overdue", code: x.code, title: x.title, meta: t.home.dueOn(fmtDate(x.endDate)), href: `/projects/${x.projectId}/tasks?task=${x.id}`, priority: x.priority });
    for (const x of active.filter((y) => isDueToday(y) && !isOverdue(y)).slice(0, 5))
      out.push({ id: `d-${x.id}`, kind: "due", code: x.code, title: x.title, meta: t.home.dueToday, href: `/projects/${x.projectId}/tasks?task=${x.id}`, priority: x.priority });
    feedbackSummaries.forEach((q, i) => {
      const n = q.data?.pendingCount ?? 0;
      if (n > 0) out.push({ id: `f-${projects[i].id}`, kind: "feedback", title: t.home.pendingFeedback(n), meta: projects[i].name, href: `/projects/${projects[i].id}/feedback`, action: t.home.open });
    });
    if ((pendingSchedules.data?.length ?? 0) > 0)
      out.push({ id: "ps", kind: "attendance", title: t.home.pendingSchedules(pendingSchedules.data!.length), meta: t.home.workSchedule, href: "/calendar?tab=pending", action: t.home.review });
    if ((checkReqs.data?.length ?? 0) > 0)
      out.push({ id: "cr", kind: "attendance", title: t.home.pendingCheckRequests(checkReqs.data!.length), meta: t.home.checkRequests, href: "/calendar?tab=requests", action: t.home.review });
    for (const n of (notifs.data ?? []).filter((x) => !x.readAt).slice(0, 8)) {
      const href = notificationHref(n);
      const text = localizedNotification(n, lang);
      if (href) out.push({ id: `n-${n.id}`, kind: notificationKind(n.data?.type), title: text.title, meta: `${text.body} · ${fmtRelative(n.createdAt)}`, href });
    }
    return out;
  }, [overdue, active, feedbackSummaries, projects, pendingSchedules.data, checkReqs.data, notifs.data, t, lang]);

  const loading = mine.isLoading;
  const checkInLabel = checkedIn && !checkedOut ? t.system.words.checkOut : t.system.words.checkIn;
  const hello = (muted: string) => (
    <>
      <p className={`text-[14px] ${muted}`}>{new Date().toLocaleDateString(dateLocale(lang), { weekday: "long", day: "2-digit", month: "2-digit", year: "numeric" })}</p>
      <h1 id="home-hello" className="mt-0.5 text-[28px] font-bold leading-tight tracking-[-0.025em]">{t.home.hello(user?.nickname || user?.name?.split(" ").slice(-1)[0] || t.home.you)}</h1>
      <p className={`mt-1 max-w-[560px] text-[15px] ${muted}`}>{loading ? t.home.summarizing : items.length === 0 ? t.home.allClear : t.home.todo(items.length, overdue.length)}</p>
    </>
  );

  return (
    <>
      <TopBar>
        <Breadcrumb items={[{ label: workspace?.name ?? "Kairso" }, { label: t.home.overview }]} />
        <TopBarSpacer />
        <Button variant="primary" onClick={() => openCreateTask()} className="max-sm:hidden"><IconPlus size={14} /> {t.home.createTask}</Button>
      </TopBar>
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto flex w-full max-w-[1200px] flex-col gap-7 px-8 pb-12 pt-4 max-sm:px-4">
          {festive ? (
            <div className="relative">
              <section aria-labelledby="home-hello" style={{ background: "var(--hero-bg)" }} className="relative overflow-hidden rounded-xl px-7 py-6 text-white">
                <Veil />
                <div className="absolute right-6 top-1/2 hidden -translate-y-1/2 flex-col items-center gap-1.5 lg:flex">
                  <Ornament theme={festive.id} className="pointer-events-none h-[84px] w-[118px] opacity-95" />
                  <HeroMusic />
                </div>
                {festive.holiday && <p className="mb-1 text-[14px] font-semibold text-white">{t.festive.greeting[festive.id as keyof typeof t.festive.greeting]}</p>}
                {hello("text-white/90")}
                <div className="mt-4 flex flex-wrap gap-2">
                  <button type="button" onClick={openCheckIn} className="inline-flex h-ctl items-center gap-1.5 rounded-md bg-white px-4 text-[14px] font-semibold text-on-white transition-colors hover:bg-white/90">
                    <IconClock size={15} /> {checkInLabel}
                  </button>
                  <span className="lg:hidden"><HeroMusicToggle /></span>
                </div>
                {music.on && music.track && <p className="mt-2 text-[13px] text-white/85" aria-live="polite">{t.festive.nowPlaying(music.track.title, credit(music.track))}</p>}
              </section>
              <Pile size="lg" radius={14} />
            </div>
          ) : (
            <section aria-labelledby="home-hello" className="flex flex-wrap items-end justify-between gap-x-6 gap-y-4 pt-2">
              <div>{hello("text-ink-muted")}</div>
              <Button onClick={openCheckIn}><IconClock size={15} /> {checkInLabel}</Button>
            </section>
          )}

          <Tabs label={t.home.overview} value={view} onChange={setView} tabs={[{ value: "month", label: t.dash.tabMonth }, { value: "todo", label: t.dash.tabTodo, count: items.length || undefined }]} />

          {view === "month" ? (
            <MonthDashboard
              params={{ month, scope: scope === "mine" ? "mine" : undefined }}
              controls={(d) => (
                <>
                  <MonthNav month={month} onChange={setMonth} />
                  {d?.canViewAll && <SegmentedControl size="sm" label={t.dash.scope} value={scope === "mine" ? "mine" : "all"} onChange={setScope} options={[{ value: "all", label: t.dash.all }, { value: "mine", label: t.dash.mine }]} />}
                </>
              )}
            />
          ) : (<>
          <MetricStrip
            metrics={[
              { label: t.home.activeTasks, value: loading ? "…" : active.length, hue: "blue", icon: <IconCheckSquare size={16} /> },
              { label: t.home.overdue, value: loading ? "…" : overdue.length, tone: overdue.length > 0 ? "danger" : "default", hue: "rose", icon: <IconAlert size={16} /> },
              { label: t.home.doneThisWeek, value: loading ? "…" : doneThisWeek.length, hue: "green", icon: <IconCircleCheck size={16} /> },
              { label: t.home.attendanceToday, value: calendar.isLoading ? "…" : checkedOut ? t.home.attFull : checkedIn ? t.home.attIn : t.home.attNone, hue: "orange", icon: <IconClock size={16} /> },
            ]}
          />

          <div className="grid grid-cols-[1.85fr_1fr] gap-x-14 gap-y-8 max-lg:grid-cols-1">
            <div className="flex min-w-0 flex-col gap-8">
              <section aria-labelledby="h-act" className="overflow-hidden bleed">
                <h2 id="h-act" style={hueVars("accent")} className="flex h-12 items-center gap-2 px-4 text-[17px] font-bold tracking-[-0.015em]"><IconBell size={17} className="text-(--hv)" />{t.home.needsYou} {items.length > 0 && <span className="text-[15px] font-semibold text-ink-faint">{items.length}</span>}
                </h2>
                <p className="-mt-2 px-4 pb-2 text-[13px] text-ink-muted">{t.home.needsYouHint}</p>
                {loading ? (
                  <div className="flex flex-col gap-2 p-3">{[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-9" />)}</div>
                ) : items.length === 0 ? (
                  <EmptyState icon={<IconCircleCheck size={26} />} title={t.home.nothingTitle} description={t.home.nothingDesc} className="py-10" />
                ) : (
                  <ul>
                    {items.map((it) => (
                      <li key={it.id} className="border-t border-line-row">
                        <Link href={it.href} className="grid min-h-14 grid-cols-[116px_84px_1fr_auto] items-center gap-3 px-4 py-1.5 hover:bg-row-hover max-sm:grid-cols-[96px_1fr_auto]">
                          <span style={hueVars(KIND_HUE[it.kind] ?? "blue")} className="flex items-center gap-2 truncate text-[13px] font-semibold text-(--h)"><span className="size-2.5 shrink-0 rounded-[3px] bg-(--hv)" aria-hidden="true" />{kindText[it.kind]}</span>
                          <span className="truncate tabular-nums text-[12.5px] text-ink-faint max-sm:hidden">{it.code ?? ""}</span>
                          <span className="min-w-0">
                            <span className="block truncate text-[14px] font-medium text-ink">{it.title}</span>
                            <span className="block truncate text-[12.5px] text-ink-faint">{it.meta}</span>
                          </span>
                          <span className="flex items-center gap-2">
                            {it.priority ? <PriorityTag priority={it.priority} showLabel={false} /> : null}
                            {it.action && <span className="text-[13px] font-medium text-accent-ink">{it.action}</span>}
                          </span>
                        </Link>
                      </li>
                    ))}
                  </ul>
                )}
              </section>

              <section aria-labelledby="h-hist" className="overflow-hidden bleed">
                <h2 id="h-hist" style={hueVars("cyan")} className="flex h-12 items-center gap-2 px-4 text-[17px] font-bold tracking-[-0.015em]"><IconZap size={17} className="text-(--hv)" />{t.home.recentActivity}</h2>
                {history.isLoading ? (
                  <div className="p-3"><Skeleton className="h-24" /></div>
                ) : (history.data ?? []).length === 0 ? (
                  <p className="px-4 py-6 text-center text-[14px] text-ink-muted">{t.home.noActivity}</p>
                ) : (
                  <ul>
                    {(history.data ?? []).map((h) => (
                      <li key={h.id} className="flex h-10 items-center gap-2.5 border-t border-line-row px-4 text-[13px]">
                        <Avatar link person={{ id: h.changedBy.id, name: h.changedBy.name, avatar: h.changedBy.avatar }} size="xs" />
                        <span className="truncate"><span className="font-medium">{memberById(h.changedBy.id)?.userName ?? h.changedBy.name}</span> <span className="text-ink-muted">{t.home.updatedField(h.field)}</span></span>
                        <span className="ml-auto shrink-0 text-[12.5px] text-ink-faint">{fmtRelative(h.createdAt)}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </section>
            </div>

            <div className="flex min-w-0 flex-col gap-8">
              <section aria-labelledby="h-proj" className="overflow-hidden bleed">
                <h2 id="h-proj" style={hueVars("teal")} className="flex h-12 items-center gap-2 px-4 text-[17px] font-bold tracking-[-0.015em]"><IconFolder size={17} className="text-(--hv)" />{t.home.projects}</h2>
                {projects.length === 0 ? (
                  <EmptyState title={t.home.noProjects} className="py-8" />
                ) : (
                  <ul>
                    {projects.map((p) => {
                      const o = overviews.data?.find((x) => x.project.id === p.id);
                      const total = o ? o.taskCount - o.taskStatusCounts.canceled : p.taskCount;
                      const done = o?.taskStatusCounts.done ?? 0;
                      const pct = total > 0 ? Math.round((done / total) * 100) : 0;
                      return (
                        <li key={p.id} className="border-t border-line-row">
                          <Link href={`/projects/${p.id}/tasks`} className="flex flex-col gap-2 px-4 py-3 hover:bg-row-hover">
                            <span className="flex items-center gap-2 text-[14px] font-medium">
                              <span className="size-2 rounded-[2px]" style={{ background: projectColor(p.id) }} />
                              <span className="flex-1 truncate">{p.name}</span>
                              <span className="tabular-nums text-[12.5px] font-normal text-ink-muted">{done}/{total}</span>
                            </span>
                            <span className="h-2 overflow-hidden rounded-[2px] bg-hover" role="progressbar" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} aria-label={t.home.progressOf(p.name)}>
                              <span className="block h-full" style={{ width: `${pct}%`, background: projectColor(p.id) }} />
                            </span>
                          </Link>
                        </li>
                      );
                    })}
                  </ul>
                )}
              </section>
              <ResourcePanel scope={{ ws: workspaceId }} />
            </div>
          </div>
          </>)}
        </div>
      </div>
    </>
  );
}
