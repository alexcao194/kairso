import SwiftUI

/// A task in a list: status ring, title, one quiet meta line (priority, code, place, due), assignees.
struct TaskRow: View {
    let task: TaskResponse
    var projectName: String?
    var moduleName: String?

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            StatusRing(status: task.status).padding(.top, 1)
            VStack(alignment: .leading, spacing: 4) {
                Text(task.title ?? "").font(.body.weight(.medium)).foregroundStyle(K.ink).lineLimit(2).multilineTextAlignment(.leading)
                HStack(spacing: 8) {
                    PriorityTag(level: priorityLevel(task.priority))
                    Mono(task.code ?? "")
                    let place = [projectName, moduleName].compactMap { $0 }.joined(separator: " · ")
                    if !place.isEmpty { Text(place).font(.caption).foregroundStyle(.secondary).lineLimit(1) }
                    if task.endDate != nil {
                        let c: Color = task.isOverdue ? .red : task.isDueToday ? K.orange.ink : .secondary
                        Label(friendlyDate(task.endDate), systemImage: "calendar").labelStyle(.titleAndIcon).font(.caption).foregroundStyle(c).lineLimit(1)
                    }
                    if (task.unreadCommentCount ?? 0) > 0 { CountBadge(count: task.unreadCommentCount ?? 0, danger: true) }
                }
            }
            Spacer(minLength: 0)
            let workers = (task.workers ?? []).map { ($0.user?.name, $0.user?.avatar) }
            if !workers.isEmpty { AvatarGroup(people: workers, size: 24, max: 2) }
        }
        .padding(.vertical, 6)
        .frame(minHeight: 44)
        .contentShape(Rectangle())
    }
}

struct StatusPicker: View {
    var current: TaskStatus?
    let onPick: (TaskStatus) -> Void
    var body: some View {
        PickerSheet(title: L("task_status"), options: taskStatuses.map { Option(value: $0, label: $0.label) }, selected: current, onSelect: onPick)
    }
}

/// Picks a UI priority level 0..3, or -1 for none.
struct PriorityPicker: View {
    var current: Int?
    let onPick: (Int?) -> Void
    var body: some View {
        PickerSheet(
            title: L("task_priority"),
            options: priorityLevels.map { Option(value: $0, label: "P\($0) · \(priorityLabel($0))") } + [Option(value: -1, label: L("priority_none"))],
            selected: current ?? -1
        ) { onPick($0 < 0 ? nil : $0) }
    }
}

/// Create a task in a project; [parentId] makes it a subtask.
struct CreateTaskSheet: View {
    let projectId: String
    var parentId: String?
    var modules: [ModuleResponse] = []
    var initialModuleId: String?
    var onCreated: (TaskResponse) -> Void = { _ in }
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @Environment(\.dismiss) private var dismiss
    @State private var title = ""
    @State private var description = ""
    @State private var status = TaskStatus.todo
    @State private var priority = -1
    @State private var moduleId: String?
    @State private var hasStart = false
    @State private var start = Date()
    @State private var hasDue = false
    @State private var due = Date()
    @State private var estimate = ""
    @State private var busy = false

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField(L("tasks_new_title_hint"), text: $title, axis: .vertical)
                    TextField(L("task_description"), text: $description, axis: .vertical).lineLimit(2...6)
                }
                Section {
                    Picker(L("task_status"), selection: $status) { ForEach(taskStatuses, id: \.self) { Text($0.label).tag($0) } }
                    Picker(L("task_priority"), selection: $priority) {
                        Text(L("priority_none")).tag(-1)
                        ForEach(priorityLevels, id: \.self) { Text("P\($0) · \(priorityLabel($0))").tag($0) }
                    }
                    if !modules.isEmpty {
                        Picker(L("task_module"), selection: $moduleId) {
                            Text(L("tasks_no_module")).tag(String?.none)
                            ForEach(modules, id: \.id) { Text($0.name ?? "").tag($0.id) }
                        }
                    }
                }
                Section {
                    Toggle(L("task_start"), isOn: $hasStart)
                    if hasStart { DatePicker(L("task_start"), selection: $start, displayedComponents: .date) }
                    Toggle(L("task_due"), isOn: $hasDue)
                    if hasDue { DatePicker(L("task_due"), selection: $due, displayedComponents: .date) }
                    TextField(L("task_estimate_hours"), text: $estimate).keyboardType(.numberPad)
                }
            }
            .navigationTitle(L(parentId == nil ? "tasks_new" : "task_add_subtask"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_create")) {
                        busy = true
                        Task {
                            let ok = await app.run {
                                let t = try await app.api.createTask(workspaceId: ws.id, projectId: projectId, body: CreateTaskRequest(
                                    description: description.isEmpty ? nil : description, endDate: hasDue ? isoDay(due) : nil, estimation: Int(estimate),
                                    moduleId: moduleId, parentId: parentId, priority: priority < 0 ? nil : priorityToAPI(priority),
                                    startDate: hasStart ? isoDay(start) : nil, status: status, title: title.trimmingCharacters(in: .whitespaces)))
                                app.realtime.invalidate(.tasks)
                                onCreated(t)
                            }
                            busy = false
                            if ok { dismiss() }
                        }
                    }
                    .disabled(title.trimmingCharacters(in: .whitespaces).isEmpty || busy)
                }
            }
            .onAppear { moduleId = initialModuleId }
        }
    }
}

/// Group by due date like the web's my-tasks page: overdue, today, next 7 days, later, none.
private func dueBuckets(_ tasks: [TaskResponse]) -> [(String, [TaskResponse])] {
    let cal = Calendar.current
    let today = cal.startOfDay(for: Date())
    let weekEnd = cal.date(byAdding: .day, value: 7, to: today)!
    func key(_ t: TaskResponse) -> String {
        guard let end = parseDay(t.endDate) else { return "none" }
        if t.status?.isClosed ?? false { return "later" }
        if t.isOverdue { return "overdue" }
        if end == today { return "today" }
        return end <= weekEnd ? "next7" : "later"
    }
    let sorted = tasks.sorted { ($0.endDate ?? "9") < ($1.endDate ?? "9") }
    return ["overdue", "today", "next7", "later", "none"].compactMap { k in
        let g = sorted.filter { key($0) == k }
        return g.isEmpty ? nil : (k, g)
    }
}

struct MyTasksView: View {
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @Environment(Router.self) private var router
    @State private var tab = "assigned"
    @State private var view = "list"
    @State private var search = ""
    @State private var projectFilter: String?
    @State private var data = Query<([TaskResponse], [ProjectResponse])>()
    @State private var pickProject = false
    @State private var createIn: SheetID?

    var body: some View {
        let all = data.data?.0 ?? []
        let projects = data.data?.1 ?? []
        let names = Dictionary(projects.map { ($0.id ?? "", $0.name ?? "") }, uniquingKeysWith: { a, _ in a })
        let list = all
            .filter { tab == "review" ? $0.status == .review : tab == "done" ? ($0.status?.isClosed ?? false) : !($0.status?.isClosed ?? false) }
            .filter { projectFilter == nil || $0.projectId == projectFilter }
            .filter { search.isEmpty || ($0.title ?? "").localizedCaseInsensitiveContains(search) || ($0.code ?? "").localizedCaseInsensitiveContains(search) }
        VStack(spacing: 0) {
            Picker("", selection: $tab) {
                Text(L("tasks_tab_assigned")).tag("assigned")
                Text(L("tasks_tab_review")).tag("review")
                Text(L("tasks_tab_done")).tag("done")
            }
            .pickerStyle(.segmented).labelsHidden().padding(.horizontal, 16).padding(.vertical, 8)
            if data.data == nil {
                if let e = data.error { ErrorStateView(error: e) { Task { await data.reload() } } } else { LoadingView() }
                Spacer()
            } else if view == "timeline" {
                GanttView(rows: list.filter { $0.startDate != nil || $0.endDate != nil }.map { t in
                    let s = parseDay(t.startDate) ?? parseDay(t.endDate)!
                    let e = parseDay(t.endDate) ?? s
                    let c = K.status(t.status).dot
                    return GanttRow(id: t.id ?? "", title: t.title ?? "", code: t.code, dot: c, bars: [GanttBar(start: s, end: max(s, e), color: c)]) { router.go(.task(t.id ?? "")) }
                }, emptyText: L("timeline_none_tasks"))
            } else {
                List {
                    if list.isEmpty { EmptyStateView(text: L("tasks_empty"), systemImage: "checkmark.circle") }
                    ForEach(dueBuckets(list), id: \.0) { key, group in
                        Section {
                            ForEach(group, id: \.id) { t in
                                NavigationLink(value: Route.task(t.id ?? "")) { TaskRow(task: t, projectName: projectFilter == nil ? names[t.projectId ?? ""] : nil) }
                            }
                        } header: {
                            HStack { Text(L("due_\(key)")); CountBadge(count: group.count) }
                        }
                    }
                }
                .listStyle(.insetGrouped)
                .refreshable { await data.reload() }
            }
        }
        .background(K.bg)
        .searchable(text: $search, prompt: L("tasks_search_hint"))
        .navigationTitle(L("tasks_my_title"))
        .tabRootToolbar()
        .toolbar {
            ToolbarItemGroup(placement: .topBarLeading) {
                Menu {
                    Picker(L("tasks_filter_project"), selection: $projectFilter) {
                        Text(L("tasks_filter_all_projects")).tag(String?.none)
                        ForEach(projects, id: \.id) { Text($0.name ?? "").tag($0.id) }
                    }
                } label: { Image(systemName: projectFilter == nil ? "line.3.horizontal.decrease.circle" : "line.3.horizontal.decrease.circle.fill") }
                .accessibilityLabel(L("tasks_filter_project"))
                Button { view = view == "list" ? "timeline" : "list" } label: {
                    Image(systemName: view == "list" ? "chart.bar.xaxis" : "list.bullet")
                }
                .accessibilityLabel(L(view == "list" ? "view_timeline" : "view_list"))
            }
            ToolbarItem(placement: .primaryAction) { Button { pickProject = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("tasks_new")) }
        }
        .query(data, id: ws.id, topics: [.tasks]) {
            async let t = app.api.allMyTasks(ws.id, archived: false)
            async let p = app.api.allProjects(ws.id)
            return try await (t, p)
        }
        .sheet(isPresented: $pickProject) {
            PickerSheet(title: L("tasks_filter_project"), options: projects.map { Option(value: $0.id ?? "", label: $0.name ?? "") }) { createIn = SheetID($0) }
        }
        .sheet(item: $createIn) { p in CreateTaskSheet(projectId: p.id) { router.go(.task($0.id ?? "")) } }
    }
}
