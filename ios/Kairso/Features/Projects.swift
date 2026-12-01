import SwiftUI

struct ProjectsView: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @StateObject private var data = Query<[ProjectOverviewResponse]>()
    @State private var creating = false

    var body: some View {
        QueryView(query: data) { list in
            List {
                if list.isEmpty { EmptyStateView(text: L("projects_empty"), systemImage: "square.grid.2x2") }
                ForEach(list, id: \.project?.id) { o in
                    RouteLink(Route.project(o.project?.id ?? "", "tasks")) { ProjectProgressRow(overview: o) }
                }
            }
            .listStyle(.insetGrouped)
        }
        .navigationTitle(L("projects_title"))
        .toolbar { ToolbarItem(placement: .primaryAction) { Button { creating = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("projects_new")) } }
        .refreshable { await data.reload() }
        .query(data, id: ws.id, topics: [.projects, .tasks]) { try await app.api.overviews(ws.id) }
        .sheet(isPresented: $creating) {
            FormSheet(title: L("projects_new"), fields: [FieldSpec(id: "name", label: L("common_name"), required: true)], confirm: L("common_create")) { v in
                Task { await app.run {
                    let p = try await app.api.createProject(workspaceId: ws.id, body: CreateProjectRequest(name: v["name"]))
                    app.realtime.invalidate(.projects)
                    router.go(.project(p.id ?? "", "tasks"))
                } }
            }
        }
    }
}

private let projectTabs = ["tasks", "board", "timeline", "modules", "feedback", "stats", "resources", "settings"]

/// Tasks and modules of one project, shared by the tasks, board and timeline tabs.
struct ProjectData {
    let tasks: [TaskResponse]
    let modules: [ModuleResponse]
}

struct ProjectView: View {
    let projectId: String
    @State var initialTab: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var overview = Query<ProjectOverviewResponse?>()
    @StateObject private var pending = Query<Int>()

    var body: some View {
        VStack(spacing: 0) {
            ChipRow(options: projectTabs, selected: $initialTab) { t in
                L("project_tab_\(t)") + (t == "feedback" && (pending.data ?? 0) > 0 ? " (\(pending.data ?? 0))" : "")
            }
            .background(K.surface)
            Divider()
            Group {
                switch initialTab {
                case "modules": ModulesTab(projectId: projectId)
                case "feedback": FeedbackTab(projectId: projectId)
                case "stats": StatsTab(projectId: projectId)
                case "resources": ProjectResourcesTab(projectId: projectId)
                case "settings": ProjectSettingsTab(projectId: projectId, project: overview.data??.project)
                default: ProjectWorkTab(projectId: projectId, mode: initialTab)
                }
            }
            .frame(maxHeight: .infinity)
        }
        .background(K.bg)
        .navigationTitle(overview.data??.project?.name ?? L("projects_title"))
        .navigationBarTitleDisplayMode(.inline)
        .query(overview, id: projectId, topics: [.projects]) { try await app.api.getProjectOverviews(workspaceId: ws.id, projectIds: projectId).items?.first }
        .query(pending, id: projectId, topics: [.feedback]) { (try? await app.api.getFeedbackSummary(workspaceId: ws.id, projectId: projectId).pendingCount) ?? 0 }
    }
}

/// Tasks list, board and timeline over the same data.
private struct ProjectWorkTab: View {
    let projectId: String
    let mode: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var data = Query<ProjectData>()

    var body: some View {
        QueryView(query: data) { d in
            switch mode {
            case "board": BoardTab(data: d) { Task { await data.reload() } }
            case "timeline": TimelineTab(data: d)
            default: ProjectTasksTab(projectId: projectId, data: d) { Task { await data.reload() } }
            }
        }
        .query(data, id: projectId, topics: [.tasks, .modules]) {
            async let t = app.api.allProjectTasks(ws.id, projectId, archived: nil)
            async let m = app.api.allModules(projectId)
            return try await ProjectData(tasks: t, modules: m)
        }
    }
}

private struct ProjectTasksTab: View {
    let projectId: String
    let data: ProjectData
    let refresh: () -> Void
    @EnvironmentObject private var router: Router
    @State private var search = ""
    @State private var groupBy = "status"
    @State private var archived = false
    @State private var creating = false

    var body: some View {
        let moduleNames = Dictionary(data.modules.map { ($0.id ?? "", $0.name ?? "") }, uniquingKeysWith: { a, _ in a })
        let filtered = data.tasks
            .filter { $0.parentId == nil || !search.isEmpty }
            .filter { archived == ($0.archived == true) }
            .filter { search.isEmpty || ($0.title ?? "").localizedCaseInsensitiveContains(search) || ($0.code ?? "").localizedCaseInsensitiveContains(search) }
        let groups: [(String, String, TaskStatus?, [TaskResponse])] = {
            switch groupBy {
            case "module":
                return (data.modules.map { ($0.id, $0.name ?? "") } + [(nil, L("tasks_no_module"))]).compactMap { id, name in
                    let l = filtered.filter { $0.moduleId == id }
                    return l.isEmpty ? nil : (id ?? "none", name, nil, l)
                }
            case "priority":
                return (priorityLevels.map { Optional($0) } + [nil]).compactMap { lvl in
                    let l = filtered.filter { priorityLevel($0.priority) == lvl }
                    return l.isEmpty ? nil : ("p\(lvl ?? -1)", priorityLabel(lvl), nil, l)
                }
            default:
                return taskStatuses.compactMap { s in
                    let l = filtered.filter { $0.status == s }
                    return l.isEmpty ? nil : (s.rawValue, s.label, s, l)
                }
            }
        }()
        List {
            Section {
                ChipRow(options: ["status", "module", "priority"], selected: $groupBy) { L("tasks_group_\($0)") }
                Toggle(L("tasks_show_archived"), isOn: $archived)
            }
            .listRowInsets(EdgeInsets(top: 0, leading: 0, bottom: 0, trailing: 16))
            if groups.isEmpty { EmptyStateView(text: L("tasks_empty")) }
            ForEach(groups, id: \.0) { key, title, status, list in
                Section {
                    ForEach(list, id: \.id) { t in
                        Button { router.go(.task(t.id ?? "")) } label: {
                            TaskRow(task: t, moduleName: groupBy == "module" ? nil : moduleNames[t.moduleId ?? ""])
                        }.buttonStyle(.plain)
                    }
                } header: {
                    HStack { if let status { StatusDot(status: status) }; Text(title); CountBadge(count: list.count); Spacer(); Mono(hoursShort(list.reduce(0) { $0 + ($1.estimation ?? 0) })) }
                }
            }
        }
        .listStyle(.insetGrouped)
        .searchable(text: $search, prompt: L("tasks_search_hint"))
        .toolbar { ToolbarItem(placement: .primaryAction) { Button { creating = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("tasks_new")) } }
        .sheet(isPresented: $creating) { CreateTaskSheet(projectId: projectId, modules: data.modules) { _ in refresh() } }
    }
}

private struct BoardTab: View {
    let data: ProjectData
    let refresh: () -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var router: Router

    var body: some View {
        let open = data.tasks.filter { $0.archived != true && $0.parentId == nil }
        ScrollView(.horizontal) {
            HStack(alignment: .top, spacing: 10) {
                ForEach(taskStatuses, id: \.self) { status in
                    let list = open.filter { $0.status == status }
                    let c = K.status(status)
                    VStack(spacing: 0) {
                        HStack {
                            StatusDot(status: status)
                            Text(status.label).font(.subheadline.weight(.semibold)).foregroundStyle(c.fg)
                            Spacer()
                            Mono("\(list.count)", color: c.fg)
                        }
                        .padding(10).background(c.bg)
                        ScrollView {
                            LazyVStack(spacing: 8) {
                                if list.isEmpty { Text(L("board_empty_column")).font(.caption).foregroundStyle(K.inkFaint).padding() }
                                ForEach(list, id: \.id) { t in
                                    Button { router.go(.task(t.id ?? "")) } label: { KCard { TaskRow(task: t).padding(.horizontal, 10) } }
                                        .buttonStyle(.plain)
                                        .contextMenu {
                                            Section(L("board_move_to")) {
                                                ForEach(taskStatuses.filter { $0 != status }, id: \.self) { s in
                                                    Button(s.label) { move(t, s) }
                                                }
                                            }
                                        }
                                }
                            }
                            .padding(8)
                        }
                    }
                    .frame(width: 290)
                    .background(K.surfaceSunken, in: RoundedRectangle(cornerRadius: 10))
                    .clipShape(RoundedRectangle(cornerRadius: 10))
                }
            }
            .padding(12)
        }
    }

    private func move(_ t: TaskResponse, _ s: TaskStatus) {
        Task { await app.run { _ = try await app.api.updateTask(taskId: t.id ?? "", body: UpdateTaskRequest(status: s)); refresh() } }
    }
}

/// Timeline: the project's dated tasks on a Gantt chart, like the web's timeline page.
private struct TimelineTab: View {
    let data: ProjectData
    @EnvironmentObject private var router: Router

    var body: some View {
        let tasks = data.tasks.filter { $0.archived != true }
        let dated = tasks.filter { $0.startDate != nil || $0.endDate != nil }
            .sorted { (parseDay($0.startDate) ?? parseDay($0.endDate) ?? .distantFuture) < (parseDay($1.startDate) ?? parseDay($1.endDate) ?? .distantFuture) }
        let rows = dated.map { t -> GanttRow in
            let s = parseDay(t.startDate) ?? parseDay(t.endDate)!
            let e = parseDay(t.endDate) ?? s
            let c = K.status(t.status).dot
            return GanttRow(id: t.id ?? "", title: t.title ?? "", code: t.code, dot: c, bars: [GanttBar(start: s, end: max(s, e), color: c)]) { router.go(.task(t.id ?? "")) }
        }
        let unscheduled = tasks.count - dated.count
        GanttView(rows: rows, banner: unscheduled > 0 ? L("timeline_unscheduled", unscheduled) : nil, emptyText: L("timeline_none_tasks"))
    }
}
