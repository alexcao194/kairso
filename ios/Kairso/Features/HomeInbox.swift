import SwiftUI

private struct HomeData {
    let tasks: [TaskResponse]
    let notifications: [NotificationResponse]
    let unread: Int
    let threads: Int
    let overviews: [ProjectOverviewResponse]
    let checkedInAt: String?
}

struct HomeView: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @StateObject private var data = Query<HomeData>()

    var body: some View {
        Group {
            if let d = data.data { list(d) } else if let e = data.error { ErrorStateView(error: e) { Task { await data.reload() } } } else { LoadingView() }
        }
        .navigationTitle(ws.workspace?.name ?? L("home_title"))
        .tabRootToolbar()
        .refreshable { await data.reload() }
        .query(data, id: ws.id, topics: [.tasks, .notifications, .projects, .attendance, .comments]) {
            let today = dayKey(Date())
            async let tasks = app.api.allMyTasks(ws.id, archived: false)
            async let notifs = app.api.listNotifications(workspaceId: ws.id, limit: 30).items ?? []
            async let unread = app.api.getUnreadNotificationCount(workspaceId: ws.id).unreadCount ?? 0
            async let threads = (try? await app.api.countThreads(workspaceId: ws.id).count) ?? 0
            async let overviews = app.api.overviews(ws.id)
            async let checkIn = try? await app.api.listMyCalendarEvents(workspaceId: ws.id, from: today, to: today).first?.sessions?.compactMap { $0.checkIn?.recordedAt }.first
            return try await HomeData(tasks: tasks, notifications: notifs, unread: unread, threads: threads, overviews: overviews, checkedInAt: checkIn ?? nil)
        }
    }

    private func list(_ d: HomeData) -> some View {
        let open = d.tasks.filter { !($0.status?.isClosed ?? false) }
        let overdue = open.filter(\.isOverdue).sorted { $0.overdueDays > $1.overdueDays }
        let dueToday = open.filter(\.isDueToday)
        let unreadNotifs = Array(d.notifications.filter { $0.readAt == nil }.prefix(6))
        let rows = overdue.prefix(6).map { ($0, true) } + dueToday.prefix(4).map { ($0, false) }
        return List {
            Section {
                MetricStrip(metrics: [
                    Metric(label: L("home_active_tasks"), value: "\(open.count)", hue: K.blue, systemImage: "checklist") { router.tab = .tasks },
                    Metric(label: L("home_overdue"), value: "\(overdue.count)", hue: K.rose, systemImage: "exclamationmark.triangle.fill") { router.tab = .tasks },
                    Metric(label: L("home_unread"), value: "\(d.unread)", hue: K.violet, systemImage: "tray.fill") { router.tab = .inbox },
                    Metric(label: L("home_threads"), value: "\(d.threads)", hue: K.cyan, systemImage: "bubble.left.and.bubble.right.fill") { router.tab = .threads },
                ])
                .listRowInsets(EdgeInsets())
                .listRowBackground(Color.clear)
            }
            Section {
                Button { router.tab = .calendar } label: {
                    KLabeled {
                        Text(d.checkedInAt.map { L("home_checked_in_at_time", fmtTime($0)) } ?? L("home_not_checked_in")).foregroundStyle(.secondary)
                    } label: {
                        Label(L("home_attendance"), systemImage: "clock.fill").foregroundStyle(K.ink)
                    }
                }
            }
            Section(L("home_needs_you")) {
                if rows.isEmpty && unreadNotifs.isEmpty {
                    Label(L("home_needs_you_empty"), systemImage: "checkmark.circle").foregroundStyle(.secondary)
                }
                ForEach(Array(rows.enumerated()), id: \.offset) { _, r in
                    ActionRow(chip: L(r.1 ? "home_kind_overdue" : "home_kind_due"), hue: r.1 ? K.rose : K.orange, code: r.0.code, title: r.0.title ?? "",
                              meta: r.1 ? L("home_overdue_days", r.0.overdueDays) : L("common_today"), priority: priorityLevel(r.0.priority)) {
                        router.go(.task(r.0.id ?? ""))
                    }
                }
                ForEach(Array(unreadNotifs.enumerated()), id: \.offset) { _, n in
                    ActionRow(chip: notificationKind(n.dataMap["type"]).label, hue: K.violet, code: nil, title: n.title ?? "", meta: relativeTime(n.createdAt), subtitle: plainText(n.body)) {
                        if let r = notificationRoute(n.dataMap) { router.go(r) } else { router.tab = .inbox }
                    }
                }
            }
            Section {
                if d.overviews.isEmpty { Text(L("projects_empty")).foregroundStyle(.secondary) }
                ForEach(Array(d.overviews.enumerated()), id: \.offset) { _, o in
                    Button { router.go(.project(o.project?.id ?? "", "tasks")) } label: { ProjectProgressRow(overview: o) }.buttonStyle(.plain)
                }
            } header: {
                HStack { Text(L("home_projects")); Spacer(); Button(L("home_all_projects")) { router.go(.projects) }.font(.footnote).textCase(nil) }
            }
        }
        .listStyle(.insetGrouped)
    }
}

/// One row of "Needs your attention": [kind] [code] [title] [meta] (UI spec ActionableRow).
private struct ActionRow: View {
    let chip: String
    let hue: Hue
    let code: String?
    let title: String
    let meta: String
    var priority: Int?
    var subtitle: String?
    let action: () -> Void
    var body: some View {
        Button(action: action) {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    Pill(text: chip, hue: hue)
                    if let code { Mono(code) }
                    PriorityTag(level: priority)
                    Spacer()
                    Text(meta).font(.caption).foregroundStyle(K.inkFaint)
                }
                Text(title).foregroundStyle(K.ink).lineLimit(2).multilineTextAlignment(.leading)
                if let subtitle, !subtitle.isEmpty { Text(subtitle).font(.caption).foregroundStyle(K.inkMuted).lineLimit(2) }
            }
            .padding(.vertical, 4)
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }
}

struct ProjectProgressRow: View {
    let overview: ProjectOverviewResponse
    var body: some View {
        let total = overview.taskCount ?? 0
        let done = overview.taskStatusCounts?.done ?? 0
        HStack(spacing: 12) {
            AvatarView(name: overview.project?.name, url: overview.project?.avatar, size: 32, seed: "p:" + (overview.project?.id ?? ""))
            VStack(alignment: .leading, spacing: 4) {
                HStack {
                    Text(overview.project?.name ?? "").foregroundStyle(K.ink).lineLimit(1)
                    Spacer()
                    Mono(L("projects_progress", done, total))
                }
                ProgressBar(done: done, total: total)
                Text(L("count_tasks", total) + " · " + L("count_members", overview.memberCount ?? 0)).font(.caption).foregroundStyle(K.inkFaint)
            }
        }
        .padding(.vertical, 4)
        .contentShape(Rectangle())
    }
}

struct InboxView: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @StateObject private var list = Paged<NotificationResponse>()
    @State private var filter = "all"

    var body: some View {
        let shown = filter == "unread" ? list.items.filter { $0.readAt == nil } : list.items
        List {
            ChipRow(options: ["all", "unread"], selected: $filter) { f in
                let n = list.items.filter { $0.readAt == nil }.count
                return f == "all" ? L("notif_all") : L("notif_unread") + (n > 0 ? " (\(n))" : "")
            }
            .listRowInsets(EdgeInsets()).listRowBackground(Color.clear)
            if shown.isEmpty, !list.loading { EmptyStateView(text: L(filter == "unread" ? "notif_empty_unread" : "notif_empty"), systemImage: "tray") }
            ForEach(shown, id: \.id) { n in
                Button { open(n) } label: { NotificationRow(n: n) }.buttonStyle(.plain)
                    .listRowBackground(n.readAt == nil ? K.accentSoft.opacity(0.4) : K.surface)
            }
            if list.hasMore { Button(L("common_load_more")) { Task { await list.loadMore() } } }
            if list.items.isEmpty, list.loading { LoadingView() }
        }
        .listStyle(.plain)
        .navigationTitle(L("nav_inbox"))
        .tabRootToolbar()
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Button { markRead(list.items.filter { $0.readAt == nil }.compactMap(\.id)) } label: { Image(systemName: "checkmark.circle") }
                    .accessibilityLabel(L("notif_mark_all_read"))
            }
        }
        .refreshable { await list.reload() }
        .paged(list, id: ws.id, topics: [.notifications]) { page in
            let r = try await app.api.listNotifications(workspaceId: ws.id, limit: 30, page: page)
            return (r.items ?? [], r.hasMore ?? false)
        }
    }

    private func markRead(_ ids: [String]) {
        guard !ids.isEmpty else { return }
        Task { await app.run { try await app.api.readNotifications(workspaceId: ws.id, body: ReadNotificationsRequest(ids: ids)); app.realtime.invalidate(.notifications) } }
    }

    private func open(_ n: NotificationResponse) {
        if n.readAt == nil { markRead([n.id ?? ""]) }
        if let r = notificationRoute(n.dataMap) { router.go(r) }
    }
}

private struct NotificationRow: View {
    let n: NotificationResponse
    var body: some View {
        let kind = notificationKind(n.dataMap["type"])
        HStack(alignment: .top, spacing: 10) {
            Circle().fill(n.readAt == nil ? K.accent : .clear).frame(width: 8, height: 8).padding(.top, 6)
            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 8) {
                    Pill(text: kind.label, hue: K.notification(kind))
                    Text(n.title ?? "").font(.subheadline.weight(.semibold)).lineLimit(1)
                }
                Text(plainText(n.body)).font(.subheadline).foregroundStyle(K.inkMuted).lineLimit(2)
            }
            Spacer()
            Text(relativeTime(n.createdAt)).font(.caption).foregroundStyle(K.inkFaint)
        }
        .padding(.vertical, 6)
        .contentShape(Rectangle())
    }
}

struct ThreadsView: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @StateObject private var list = Paged<ThreadResponse>()
    @State private var filter = "all"

    var body: some View {
        let shown = list.items.filter { filter == "unread" ? ($0.unreadCommentCount ?? 0) > 0 : filter == "mentions" ? $0.mentioned == true : true }
        List {
            ChipRow(options: ["all", "unread", "mentions"], selected: $filter) {
                L($0 == "unread" ? "threads_filter_unread" : $0 == "mentions" ? "threads_filter_mentions" : "common_all")
            }
            .listRowInsets(EdgeInsets()).listRowBackground(Color.clear)
            if shown.isEmpty, !list.loading { EmptyStateView(text: L("threads_empty"), systemImage: "bubble.left.and.bubble.right") }
            ForEach(shown, id: \.id) { t in
                Button { router.go(.task(t.id ?? "")) } label: { ThreadRow(t: t) }.buttonStyle(.plain)
            }
            if list.hasMore { Button(L("common_load_more")) { Task { await list.loadMore() } } }
            if list.items.isEmpty, list.loading { LoadingView() }
        }
        .listStyle(.plain)
        .navigationTitle(L("threads_title"))
        .tabRootToolbar()
        .refreshable { await list.reload() }
        .paged(list, id: ws.id, topics: [.comments]) { page in
            let r = try await app.api.listThreads(workspaceId: ws.id, limit: 30, page: page)
            return (r.items ?? [], r.hasMore ?? false)
        }
    }
}

private struct ThreadRow: View {
    let t: ThreadResponse
    var body: some View {
        let c = t.latestComment
        let unread = (t.unreadCommentCount ?? 0) > 0
        HStack(alignment: .top, spacing: 12) {
            AvatarView(name: c?.authorName, url: c?.authorAvatar, size: 36, profileId: c?.authorId)
            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 6) {
                    StatusDot(status: t.status)
                    Mono(t.code ?? "")
                    if t.mentioned == true { Pill(text: L("threads_mentioned"), hue: K.violet) }
                    Spacer()
                    Text(relativeTime(c?.createdAt ?? t.updatedAt)).font(.caption).foregroundStyle(K.inkFaint)
                }
                Text(t.title ?? "").fontWeight(unread ? .semibold : .regular).lineLimit(1)
                if let c {
                    HStack {
                        Text("\(c.authorName ?? ""): \(plainText(c.content))").font(.subheadline).foregroundStyle(K.inkMuted).lineLimit(2)
                        Spacer()
                        CountBadge(count: t.unreadCommentCount ?? 0, danger: true)
                    }
                }
            }
        }
        .padding(.vertical, 6)
        .contentShape(Rectangle())
    }
}
