import SwiftUI

/// The workspace the user is working in, with who they are and what they may do.
@MainActor
final class WorkspaceContext: ObservableObject {
    let id: String
    @Published var workspace: WorkspaceResponse?
    @Published var me: UserResponse?
    @Published var role: String?
    @Published var permissions: Set<String> = []

    init(id: String) { self.id = id }

    var isAdmin: Bool { role == "holder" || role == "admin" }
    var isHolder: Bool { role == "holder" }
    /// Optional features, off by default. Payroll is computed from KPI, so it is never on alone.
    var kpiOn: Bool { workspace?.kpiEnabled == true }
    var payrollOn: Bool { workspace?.payrollEnabled == true }
    /// False for a permission that belongs to a feature the workspace has not turned on.
    func permInUse(_ p: String) -> Bool {
        switch p {
        case "kpi.settings": return kpiOn
        case "payroll.manage": return payrollOn
        default: return true
        }
    }
    func can(_ p: String) -> Bool { permInUse(p) && (role == "holder" || permissions.contains(p)) }
}

/// Destinations pushed on a tab's stack (only ids travel through routes).
enum Route: Hashable {
    case task(String)
    case project(String, String)
    case projects, files, quotes, customers, meetings, settings, whatsNew, workspaces
    case quote(String)
    case meeting(String)
    case performance(String)
    case member(String)
    /// Someone's profile; nil is the user's own.
    case profile(String?)
    case analytics(String)
    case kpiSheet(String, String)
    case settingsSection(String)
    case calendar(String)
    case org(String)
}

enum Tab: String, CaseIterable {
    case home, inbox, tasks, threads, calendar
    var title: String {
        switch self {
        case .home: return L("nav_home"); case .inbox: return L("nav_inbox"); case .tasks: return L("nav_my_tasks")
        case .threads: return L("nav_threads"); case .calendar: return L("nav_calendar")
        }
    }
    var icon: String {
        switch self {
        case .home: return "house"; case .inbox: return "tray"; case .tasks: return "checkmark.square"
        case .threads: return "bubble.left.and.bubble.right"; case .calendar: return "calendar"
        }
    }
}

@MainActor
final class Router: ObservableObject {
    @Published var tab: Tab = .home
    @Published var paths: [Tab: [Route]] = [:]
    @Published var menuOpen = false
    @Published var calendarTab = "month"

    func go(_ r: Route) {
        if case .calendar(let t) = r {
            calendarTab = t
            tab = .calendar
            return
        }
        paths[tab, default: []].append(r)
    }
    func back() { _ = paths[tab]?.popLast() }
    func binding(_ t: Tab) -> Binding<[Route]> {
        Binding(get: { self.paths[t] ?? [] }, set: { self.paths[t] = $0 })
    }
}

/// Where a notification (in-app or push) should take the user; mirrors web/lib/domain/notification.ts.
func notificationRoute(_ d: [String: String]) -> Route? {
    let projectId = d["projectId"] ?? ""
    let target = d["targetID"] ?? d["targetId"] ?? d["taskId"] ?? ""
    switch d["type"] {
    case "task_assigned", "task_unassigned", "task_status_updated", "task_fault_holder_assigned", "task_fault_holder_unassigned",
         "task_deadline_reminder", "task_comment_added", "task_mentioned", "task_updated":
        if !target.isEmpty { return .task(target) }
        return projectId.isEmpty ? nil : .project(projectId, "tasks")
    case "project_member_added", "project_member_role_updated", "project_transferred": return target.isEmpty ? .projects : .project(target, "tasks")
    case "workspace_member_role_updated": return .settingsSection("members")
    case "workspace_invitation": return .workspaces
    case "initiative_created": return .performance("initiatives")
    case "customer_feedback_created": return .performance("feedbacks")
    case "project_feedback_created": return projectId.isEmpty ? nil : .project(projectId, "feedback")
    case "kpi_sheet_to_sign", "kpi_sheet_completed", "kpi_sheet_returned": return target.isEmpty ? .analytics("sheets") : .kpiSheet(target, d["period"] ?? monthKey(Date()))
    case "late_log_created": return .calendar("late")
    case "work_schedule_registration": return .calendar("team")
    case "attendance_correction_request_submitted", "attendance_correction_request_approved", "attendance_correction_request_rejected": return .calendar("requests")
    case "attendance_check_in_reminder", "attendance_check_out_reminder", "work_schedule_approved", "work_schedule_rejected": return .calendar("month")
    case "daily_report_reminder": return .calendar("reports")
    default: return nil
    }
}

@ViewBuilder
func destination(_ r: Route) -> some View {
    switch r {
    case .task(let id): TaskDetailView(taskId: id)
    case .project(let id, let tab): ProjectView(projectId: id, initialTab: tab)
    case .projects: ProjectsView()
    case .files: FilesView()
    case .quotes: QuotesView()
    case .quote(let id): QuoteDetailView(quoteId: id)
    case .customers: CustomersView()
    case .meetings: MeetingsView()
    case .meeting(let id): MeetingDetailView(meetingId: id)
    case .performance(let tab): PerformanceView(initialTab: tab)
    case .analytics(let tab): AnalyticsView(initialTab: tab)
    case .kpiSheet(let id, let month): KpiSheetView(memberId: id, monthKeyValue: month)
    case .member(let id): MemberBreakdownView(memberId: id)
    case .profile(let id): ProfileView(userId: id)
    case .settings: SettingsView()
    case .settingsSection(let s): SettingsSectionView(section: s)
    case .whatsNew: WhatsNewView()
    case .workspaces: WorkspacePickerView(embedded: true)
    case .calendar(let t): CalendarView(initialTab: t)
    case .org(let t): OrgView(initialTab: t)
    }
}

/// Signed in, with a workspace: five tabs plus the workspace menu.
struct MainShell: View {
    @EnvironmentObject private var app: AppModel
    @StateObject private var ws: WorkspaceContext
    @StateObject private var router = Router()
    @State private var loaded = false
    @StateObject private var unread = Query<Int>()
    @StateObject private var myCount = Query<Int>()
    @StateObject private var threadCount = Query<Int>()

    init(workspaceId: String) { _ws = StateObject(wrappedValue: WorkspaceContext(id: workspaceId)) }

    var body: some View {
        Group {
            if loaded {
                // Tapping the tab you're already on goes back to its first screen (standard iOS behaviour):
                // from a project opened in Tổng quan, tapping Tổng quan did nothing.
                TabView(selection: Binding(get: { router.tab }, set: { t in
                    if t == router.tab { router.paths[t] = [] }
                    router.tab = t
                })) {
                    ForEach(Tab.allCases, id: \.self) { t in
                        KPathStack(path: router.binding(t)) { root(t) } destination: { AnyView(destination($0)) }
                        .tabItem { Label(t.title, systemImage: t.icon) }
                        .badge(badge(t))
                        .tag(t)
                    }
                }
                .tint(K.accent)
                // Rebuild with the new accent when the workspace's brand color changes.
                .id(ws.workspace?.brandColor ?? Brand.defaultHex)
                .sheet(isPresented: $router.menuOpen) { WorkspaceMenu() }
            } else {
                LoadingView()
            }
        }
        .environmentObject(ws)
        .environmentObject(router)
        .task(id: ws.id) { await loadContext() }
        .query(unread, id: ws.id, topics: [.notifications]) { try await app.api.getUnreadNotificationCount(workspaceId: ws.id).unreadCount ?? 0 }
        .query(myCount, id: ws.id, topics: [.tasks]) { try await app.api.countMyActiveTasks(workspaceId: ws.id).count ?? 0 }
        .query(threadCount, id: ws.id, topics: [.comments]) { try await app.api.countThreads(workspaceId: ws.id).count ?? 0 }
        .onReceive(app.realtime.invalidations) { hit in
            if hit.contains(.me) || hit.contains(.workspaces) || hit.contains(.members) { Task { await loadContext() } }
        }
        .onDisappear { Brand.hex = nil }
        .onAppear {
            app.realtime.start()
            app.requestPush()
            if let t = app.pushToken { app.registerPushToken(t) }
        }
        .onValueChange(of: app.pendingPush) { data in
            guard let data else { return }
            if let target = data["workspaceId"], !target.isEmpty, target != ws.id { app.workspaceId = target }
            if let r = notificationRoute(data) { router.go(r) }
            app.pendingPush = nil
        }
    }

    private func badge(_ t: Tab) -> Int {
        switch t {
        case .inbox: return unread.data ?? 0
        case .tasks: return myCount.data ?? 0
        case .threads: return threadCount.data ?? 0
        default: return 0
        }
    }

    @ViewBuilder
    private func root(_ t: Tab) -> some View {
        switch t {
        case .home: HomeView()
        case .inbox: InboxView()
        case .tasks: MyTasksView()
        case .threads: ThreadsView()
        case .calendar: CalendarView(initialTab: router.calendarTab).id(router.calendarTab)
        }
    }

    private func loadContext() async {
        async let me = try? app.api.getCurrentUser()
        async let perms = try? app.api.getPermissions(workspaceId: ws.id)
        async let list = try? app.api.listWorkspaces(limit: 100).items
        let (m, p, l) = await (me, perms, list)
        if let l, !l.isEmpty, !l.contains(where: { $0.id == ws.id }) {
            app.workspaceId = nil
            return
        }
        ws.me = m
        ws.role = p?.role
        ws.permissions = Set(p?.mine ?? [])
        ws.workspace = l?.first { $0.id == ws.id }
        Brand.hex = ws.workspace?.brandColor ?? Brand.defaultHex
        loaded = true
    }
}

/// Toolbar button with the workspace avatar that opens the workspace menu.
struct MenuButton: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var router: Router
    @EnvironmentObject private var ws: WorkspaceContext
    var body: some View {
        Button { router.menuOpen = true } label: {
            AvatarView(name: ws.workspace?.name, url: ws.workspace?.avatar, size: 30, seed: ws.id)
                .overlay(alignment: .topTrailing) { if app.update != nil { UpdateDot() } }
        }
        .accessibilityLabel(L("nav_workspace_menu"))
        .accessibilityValue(app.update.map { L("update_available", $0.version) } ?? "")
    }
}

/// Toolbar button with the user's avatar that opens their own profile.
struct ProfileButton: View {
    @EnvironmentObject private var router: Router
    @EnvironmentObject private var ws: WorkspaceContext
    var body: some View {
        Button { router.go(.profile(nil)) } label: { AvatarView(name: ws.me?.name, url: ws.me?.avatar, size: 30) }
            .accessibilityLabel(L("settings_profile"))
    }
}

extension View {
    /// Standard top bar for tab roots: the user's own profile first, the workspace menu last.
    func tabRootToolbar() -> some View {
        toolbar {
            ToolbarItem(placement: .navigationBarLeading) { ProfileButton() }
            ToolbarItem(placement: .navigationBarTrailing) { MenuButton() }
        }
    }
}

/// Everything that doesn't fit the five tabs: the mobile stand-in for the web sidebar.
struct WorkspaceMenu: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var router: Router
    @EnvironmentObject private var ws: WorkspaceContext
    @Environment(\.dismiss) private var dismiss
    @State private var confirmSignOut = false

    private struct Item: Identifiable {
        var id: String { label }
        let route: Route, label: String, icon: String, hue: Hue
    }

    var body: some View {
        KNavStack {
            List {
                Button { go(.workspaces) } label: {
                    HStack(spacing: 12) {
                        AvatarView(name: ws.workspace?.name, url: ws.workspace?.avatar, size: 40, seed: ws.id)
                        VStack(alignment: .leading) {
                            Text(ws.workspace?.name ?? "").font(.headline).foregroundStyle(K.ink)
                        }
                        Spacer()
                        Image(systemName: "arrow.left.arrow.right").foregroundStyle(K.inkFaint)
                    }
                }
                Button { go(.profile(nil)) } label: {
                    HStack(spacing: 12) {
                        AvatarView(name: ws.me?.name, url: ws.me?.avatar, size: 40)
                        VStack(alignment: .leading) {
                            Text(ws.me?.name ?? "").font(.headline).foregroundStyle(K.ink)
                            Text(L("settings_profile")).font(.caption).foregroundStyle(K.inkFaint)
                        }
                    }
                }
                UpdateRow()
                section(L("nav_section_work"), [
                    Item(route: .projects, label: L("nav_projects"), icon: "square.grid.2x2", hue: K.blue),
                    Item(route: .files, label: L("nav_files"), icon: "folder", hue: K.cyan),
                    Item(route: .meetings, label: L("nav_meetings"), icon: "doc.text", hue: K.teal),
                ])
                section(L("nav_section_business"), [
                    Item(route: .quotes, label: L("nav_quotes"), icon: "doc.plaintext", hue: K.green),
                    Item(route: .customers, label: L("nav_customers"), icon: "person.2", hue: K.amber),
                ])
                section(L("nav_section_workspace"), [
                    Item(route: .performance("initiatives"), label: L("nav_initiatives"), icon: "lightbulb", hue: K.pink),
                    Item(route: .analytics("kpi"), label: L("nav_analytics"), icon: "chart.bar", hue: K.violet),
                    Item(route: .org("chart"), label: L("nav_org"), icon: "building.2", hue: K.teal),
                    Item(route: .settingsSection("members"), label: L("nav_members"), icon: "person.3", hue: K.orange),
                    Item(route: .settings, label: L("nav_settings"), icon: "gearshape", hue: K.blue),
                    Item(route: .whatsNew, label: L("nav_whats_new"), icon: "sparkles", hue: K.rose),
                ])
                Section {
                    Button(role: .destructive) { confirmSignOut = true } label: {
                        Label(L("nav_sign_out"), systemImage: "rectangle.portrait.and.arrow.right")
                    }
                }
            }
            .navigationTitle(L("nav_workspace_menu"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button(L("common_close")) { dismiss() } } }
            .confirmationDialog(L("nav_sign_out_confirm"), isPresented: $confirmSignOut, titleVisibility: .visible) {
                Button(L("nav_sign_out"), role: .destructive) { Task { await app.signOut() } }
            }
        }
    }

    private func section(_ title: String, _ items: [Item]) -> some View {
        Section(title) {
            ForEach(items) { i in
                Button { go(i.route) } label: {
                    HStack(spacing: 12) {
                        IconTile(systemImage: i.icon, hue: i.hue)
                        Text(i.label).foregroundStyle(K.ink)
                    }
                }
            }
        }
    }

    private func go(_ r: Route) {
        dismiss()
        router.go(r)
    }
}
