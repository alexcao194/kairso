import SwiftUI

// MARK: Modules

struct ModulesTab: View {
    let projectId: String
    @EnvironmentObject private var app: AppModel
    @StateObject private var modules = Query<[ModuleResponse]>()
    @State private var editing: ModuleResponse?
    @State private var creating = false
    @State private var newSprintFor: SheetID?
    @State private var view = "list"

    var body: some View {
        VStack(spacing: 0) {
            Picker("", selection: $view) {
                Text(L("view_list")).tag("list")
                Text(L("view_timeline")).tag("timeline")
            }
            .pickerStyle(.segmented).labelsHidden().padding(.horizontal, 16).padding(.vertical, 8)
            if view == "timeline" {
                GanttView(rows: timelineRows(modules.data ?? []), defaultZoom: .month, emptyText: L("timeline_none_modules"))
            } else {
                moduleList
            }
        }
        .toolbar { ToolbarItem(placement: .primaryAction) { Button { creating = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("modules_new")) } }
        .query(modules, id: projectId, topics: [.modules]) { try await app.api.allModules(projectId) }
        .sheet(isPresented: $creating) {
            ModuleSheet(module: nil) { name, start, end, _ in
                update { _ = try await app.api.createModule(projectId: projectId, body: CreateModuleRequest(endDate: end.map(isoDay), name: name, startDate: start.map(isoDay))) }
            }
        }
        .sheet(item: $editing) { m in
            ModuleSheet(module: m, onDelete: { update { try await app.api.deleteModule(moduleId: m.id ?? "") } }) { name, start, end, status in
                update { _ = try await app.api.updateModule(moduleId: m.id ?? "", body: UpdateModuleRequest(endDate: end.map(isoDay), name: name, startDate: start.map(isoDay), status: status)) }
            }
        }
        .sheet(item: $newSprintFor) { mid in SprintSheet { name, goal, start, end in
            update { _ = try await app.api.createSprint(moduleId: mid.id, body: CreateModuleSprintRequest(endDate: dayKey(end), goal: goal.isEmpty ? nil : goal, name: name, startDate: dayKey(start))) }
        } }
    }

    /// One bar per sprint (or the module's dates), plus the release day.
    private func timelineRows(_ list: [ModuleResponse]) -> [GanttRow] {
        list.compactMap { m in
            var bars: [GanttBar] = (m.sprints ?? []).compactMap { sp in
                guard let s = parseDay(sp.startDate) else { return nil }
                let e = parseDay(sp.endDate) ?? s
                let color = sp.status == .active ? K.amber.vivid : sp.status == .completed ? K.green.vivid : K.blue.vivid
                return GanttBar(start: s, end: max(s, e), color: color, label: sp.name ?? "")
            }
            if bars.isEmpty, let s = parseDay(m.startDate) { bars.append(GanttBar(start: s, end: max(s, parseDay(m.endDate) ?? s), color: K.module(m.status).vivid)) }
            let release = m.status == .released ? (parseDay(m.releasedAt) ?? parseDay(m.endDate)) : parseDay(m.endDate)
            if let r = release { bars.append(GanttBar(start: r, end: r, color: K.violet.vivid)) }
            return bars.isEmpty ? nil : GanttRow(id: m.id ?? "", title: m.name ?? "", bars: bars) { editing = m }
        }
    }

    private var moduleList: some View {
        List {
            if let list = modules.data {
                if list.isEmpty { EmptyStateView(text: L("modules_empty")) }
                ForEach(list, id: \.id) { m in
                    Section {
                        VStack(alignment: .leading, spacing: 6) {
                            HStack {
                                Text(m.name ?? "").font(.headline)
                                Spacer()
                                Pill(text: moduleStatusLabel(m.status), hue: K.module(m.status), dot: true)
                                Button { editing = m } label: { Image(systemName: "pencil") }.buttonStyle(.borderless).accessibilityLabel(L("common_edit"))
                            }
                            HStack(spacing: 12) {
                                Mono("\(fmtDate(m.startDate)) → \(fmtDate(m.endDate))")
                                Mono(L("count_tasks", m.taskCount ?? 0) + " · " + hoursShort(m.totalEstimation))
                            }
                        }
                        DisclosureGroup(L("module_sprints") + " (\(m.sprints?.count ?? 0))") {
                            ForEach(m.sprints ?? [], id: \.id) { s in
                                Menu {
                                    ForEach(SprintStatus.allCases, id: \.self) { st in
                                        Button(sprintStatusLabel(st)) { update { _ = try await app.api.updateSprint(moduleId: m.id ?? "", sprintId: s.id ?? "", body: UpdateModuleSprintRequest(status: st)) } }
                                    }
                                    Button(L("common_delete"), role: .destructive) { update { _ = try await app.api.deleteSprint(moduleId: m.id ?? "", sprintId: s.id ?? "") } }
                                } label: {
                                    HStack {
                                        VStack(alignment: .leading) {
                                            Text(s.name ?? "").foregroundStyle(K.ink)
                                            Text([ "\(fmtDayMonth(s.startDate)) → \(fmtDayMonth(s.endDate))", s.goal ].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                                        }
                                        Spacer()
                                        Pill(text: sprintStatusLabel(s.status), hue: s.status == .active ? K.amber : s.status == .completed ? K.green : K.blue)
                                    }
                                }
                            }
                            Button { newSprintFor = SheetID(m.id ?? "") } label: { Label(L("module_new_sprint"), systemImage: "plus") }
                        }
                        ModuleAttachments(moduleId: m.id ?? "")
                    }
                }
            } else if let e = modules.error {
                ErrorStateView(error: e) { Task { await modules.reload() } }
            } else { LoadingView() }
        }
        .listStyle(.insetGrouped)
        .refreshable { await modules.reload() }
    }

    private func update(_ block: @escaping () async throws -> Void) {
        Task { await app.run { try await block(); await modules.reload() } }
    }
}

extension ModuleResponse: Identifiable {}

private struct ModuleSheet: View {
    let module: ModuleResponse?
    var onDelete: (() -> Void)?
    let onSave: (String, Date?, Date?, ModuleStatus?) -> Void
    @State private var name = ""
    @State private var hasStart = false
    @State private var start = Date()
    @State private var hasEnd = false
    @State private var end = Date()
    @State private var status: ModuleStatus = .backlog
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        KNavStack {
            Form {
                TextField(L("common_name"), text: $name)
                Toggle(L("common_start"), isOn: $hasStart)
                if hasStart { DatePicker(L("common_start"), selection: $start, displayedComponents: .date) }
                Toggle(L("common_end"), isOn: $hasEnd)
                if hasEnd { DatePicker(L("common_end"), selection: $end, displayedComponents: .date) }
                if module != nil {
                    Picker(L("common_status"), selection: $status) { ForEach(ModuleStatus.allCases, id: \.self) { Text(moduleStatusLabel($0)).tag($0) } }
                    if let onDelete { Button(L("common_delete"), role: .destructive) { onDelete(); dismiss() } }
                }
            }
            .navigationTitle(L(module == nil ? "modules_new" : "common_edit")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_save")) { onSave(name, hasStart ? start : nil, hasEnd ? end : nil, module == nil ? nil : status); dismiss() }
                        .disabled(name.trimmingCharacters(in: .whitespaces).isEmpty)
                }
            }
            .onAppear {
                name = module?.name ?? ""
                if let s = parseDate(module?.startDate) { hasStart = true; start = s }
                if let e = parseDate(module?.endDate) { hasEnd = true; end = e }
                status = module?.status ?? .backlog
            }
        }
    }
}

private struct SprintSheet: View {
    let onSave: (String, String, Date, Date) -> Void
    @State private var name = ""
    @State private var goal = ""
    @State private var start = Date()
    @State private var end = Calendar.current.date(byAdding: .day, value: 13, to: Date())!
    @Environment(\.dismiss) private var dismiss
    var body: some View {
        KNavStack {
            Form {
                TextField(L("common_name"), text: $name)
                KMultiField(L("module_sprint_goal"), text: $goal)
                DatePicker(L("common_start"), selection: $start, displayedComponents: .date)
                DatePicker(L("common_end"), selection: $end, displayedComponents: .date)
            }
            .navigationTitle(L("module_new_sprint")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) { Button(L("common_create")) { onSave(name, goal, start, end); dismiss() }.disabled(name.isEmpty) }
            }
        }
    }
}

private struct ModuleAttachments: View {
    let moduleId: String
    @EnvironmentObject private var app: AppModel
    @StateObject private var list = Query<[ModuleAttachmentResponse]>()
    @State private var importing = false
    var body: some View {
        DisclosureGroup(L("module_attachments") + " (\(list.data?.count ?? 0))") {
            ForEach(list.data ?? [], id: \.id) { a in
                HStack {
                    if let u = URL(string: a.fileUrl ?? "") { Link(destination: u) { Label(a.fileName ?? "", systemImage: "doc") } }
                    Spacer()
                    Text(formatBytes(a.sizeBytes)).font(.caption).foregroundStyle(K.inkFaint)
                }
                .swipeActions {
                    Button(L("common_delete"), role: .destructive) { Task { await app.run { try await app.api.deleteModuleAttachment(moduleId: moduleId, attachmentId: a.id ?? ""); await list.reload() } } }
                }
            }
            Button { importing = true } label: { Label(L("common_upload"), systemImage: "paperclip") }
        }
        .query(list, id: moduleId, topics: [.modules]) { try await app.api.listModuleAttachments(moduleId: moduleId) }
        .fileImporter(isPresented: $importing, allowedContentTypes: [.item]) { r in
            guard case .success(let url) = r, let f = try? PickedFile.read(url) else { return }
            Task { await app.run {
                let u = try await app.upload(f, kind: "module_file", owner: moduleId)
                _ = try await app.api.addModuleAttachment(moduleId: moduleId, body: CreateModuleAttachmentRequest(contentType: u.contentType, fileName: u.fileName, fileUrl: u.fileURL, sizeBytes: u.size))
                await list.reload()
            } }
        }
    }
}

// MARK: Feedback

struct FeedbackTab: View {
    let projectId: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @State private var status: String?
    @StateObject private var list = Paged<ProjectFeedbackResponse>()
    @State private var open: ProjectFeedbackResponse?
    @State private var creating = false

    var body: some View {
        List {
            ChipRow(options: [String?.none] + FeedbackStatus.allCases.map { Optional($0.rawValue) }, selected: $status) { s in
                s == nil ? L("common_all") : feedbackStatusLabel(FeedbackStatus(rawValue: s!))
            }
            .listRowInsets(EdgeInsets()).listRowBackground(Color.clear)
            if list.items.isEmpty, !list.loading { EmptyStateView(text: L("feedback_empty")) }
            ForEach(list.items, id: \.id) { f in
                Button { open = f } label: {
                    VStack(alignment: .leading, spacing: 4) {
                        HStack(spacing: 6) {
                            Mono(f.code ?? "")
                            Pill(text: feedbackTypeLabel(f.feedbackType), hue: f.feedbackType == .bug ? K.rose : K.blue)
                            PriorityTag(level: priorityLevel(f.priority))
                            Spacer()
                            Pill(text: feedbackStatusLabel(f.status), hue: K.feedback(f.status), dot: true)
                        }
                        Text(f.content ?? "").foregroundStyle(K.ink).lineLimit(3)
                        Text([f.featureName, f.submitterName, f.submitterCompany, fmtDate(f.createdAt)].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                    }
                }
                .buttonStyle(.plain)
            }
            if list.hasMore { Button(L("common_load_more")) { Task { await list.loadMore() } } }
        }
        .listStyle(.plain)
        .toolbar { ToolbarItem(placement: .primaryAction) { Button { creating = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("feedback_new")) } }
        .refreshable { await list.reload() }
        .paged(list, id: "\(projectId)-\(status ?? "")", topics: [.feedback]) { page in
            let r = try await app.api.listProjectFeedbacks(workspaceId: ws.id, projectId: projectId, status: status, limit: 30, page: page)
            return (r.items ?? [], r.hasMore ?? false)
        }
        .sheet(item: $open) { f in FeedbackDetailSheet(feedback: f) { Task { await list.reload() } } }
        .sheet(isPresented: $creating) { CreateFeedbackSheet(projectId: projectId) { Task { await list.reload() } } }
    }
}

/// Same fields as the web form; the server requires feature, content, submitter, company and priority.
private struct CreateFeedbackSheet: View {
    let projectId: String
    let onCreated: () -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @Environment(\.dismiss) private var dismiss
    @State private var feature = ""
    @State private var content = ""
    @State private var type = FeedbackType.feature
    @State private var priority = 2
    @State private var name = ""
    @State private var company = ""
    @State private var images: [String] = []
    @State private var uploading = false
    @State private var saving = false

    private var valid: Bool {
        [feature, content, name, company].allSatisfy { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
    }

    var body: some View {
        KNavStack {
            Form {
                Section {
                    TextField(L("feedback_feature_name") + " *", text: $feature)
                    KMultiField(L("common_content") + " *", text: $content, lines: 3...8)
                }
                Section {
                    Picker(L("feedback_type"), selection: $type) {
                        ForEach(FeedbackType.allCases, id: \.self) { Text(feedbackTypeLabel($0)).tag($0) }
                    }
                    Picker(L("task_priority") + " *", selection: $priority) {
                        ForEach(priorityLevels, id: \.self) { Text(priorityLabel($0)).tag($0) }
                    }
                }
                Section {
                    TextField(L("feedback_submitter") + " *", text: $name)
                    TextField(L("feedback_company") + " *", text: $company)
                }
                Section(L("feedback_images")) {
                    ForEach(images, id: \.self) { u in
                        HStack {
                            if let url = URL(string: u) { CachedImage(url: url).frame(width: 44, height: 44).clipShape(RoundedRectangle(cornerRadius: 6)) }
                            Spacer()
                            Button(role: .destructive) { images.removeAll { $0 == u } } label: { Image(systemName: "xmark.circle.fill") }
                        }
                    }
                    if uploading { ProgressView() }
                    KPhotoPicker(L("feedback_attach_image")) { data in
                        uploading = true
                        Task {
                            _ = await app.run {
                                let f = PickedFile(name: "feedback-\(Int(Date().timeIntervalSince1970)).jpg", contentType: "image/jpeg", data: data)
                                images.append(try await app.upload(f, kind: "project", owner: projectId).fileURL)
                            }
                            uploading = false
                        }
                    }
                }
            }
            .navigationTitle(L("feedback_new")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_save")) {
                        saving = true
                        Task {
                            // Stay open on failure so the error shows over the form and nothing typed is lost.
                            let ok = await app.run {
                                _ = try await app.api.createProjectFeedback(workspaceId: ws.id, projectId: projectId, body: CreateProjectFeedbackRequest(
                                    content: content.trimmingCharacters(in: .whitespacesAndNewlines),
                                    featureName: feature.trimmingCharacters(in: .whitespaces), feedbackType: type.rawValue,
                                    images: images.isEmpty ? nil : images, priority: priorityToAPI(priority),
                                    submitterCompany: company.trimmingCharacters(in: .whitespaces), submitterName: name.trimmingCharacters(in: .whitespaces)))
                                onCreated()
                            }
                            saving = false
                            if ok { dismiss() }
                        }
                    }
                    .disabled(!valid || uploading || saving)
                }
            }
            .onAppear { if name.isEmpty { name = ws.me?.name ?? "" } }
        }
    }
}

extension ProjectFeedbackResponse: Identifiable {}

private struct FeedbackDetailSheet: View {
    let feedback: ProjectFeedbackResponse
    let onChanged: () -> Void
    @EnvironmentObject private var app: AppModel
    @Environment(\.dismiss) private var dismiss
    @State private var response = ""
    @State private var hasFix = false
    @State private var fix = Date()
    @State private var status: FeedbackStatus = .pending

    var body: some View {
        KNavStack {
            Form {
                Section {
                    Text(feedback.content ?? "")
                    ForEach(feedback.images ?? [], id: \.self) { u in if let url = URL(string: u) { Link(url.lastPathComponent, destination: url) } }
                    KLabeled(L("feedback_submitter"), value: [feedback.submitterName, feedback.submitterCompany].compactMap { $0 }.joined(separator: " · "))
                    KLabeled(L("feedback_feature_name"), value: feedback.featureName ?? "—")
                }
                Section {
                    Picker(L("common_status"), selection: $status) { ForEach(FeedbackStatus.allCases, id: \.self) { Text(feedbackStatusLabel($0)).tag($0) } }
                }
                Section(L("feedback_response")) {
                    KMultiField(L("feedback_response_hint"), text: $response, lines: 3...8)
                    Toggle(L("feedback_expected_fix"), isOn: $hasFix)
                    if hasFix { DatePicker(L("feedback_expected_fix"), selection: $fix, displayedComponents: .date) }
                }
                if !(feedback.tasks ?? []).isEmpty {
                    Section(L("feedback_linked_tasks")) {
                        ForEach(feedback.tasks ?? [], id: \.code) { t in KLabeled(t.code ?? "", value: TaskStatus(rawValue: t.status ?? "backlog").label) }
                    }
                }
            }
            .navigationTitle(feedback.code ?? L("project_tab_feedback")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_save")) {
                        Task {
                            await app.run {
                                if status != feedback.status { _ = try await app.api.setProjectFeedbackStatus(feedbackId: feedback.id ?? "", body: UpdateFeedbackStatusRequest(status: status)) }
                                if response != (feedback.response ?? "") || hasFix != (feedback.expectedFixDate != nil) {
                                    _ = try await app.api.setProjectFeedbackResponse(feedbackId: feedback.id ?? "", body: UpdateFeedbackResponseRequest(expectedFixDate: hasFix ? isoDay(fix) : nil, response: response))
                                }
                                onChanged()
                            }
                            dismiss()
                        }
                    }
                }
            }
            .onAppear {
                response = feedback.response ?? ""
                status = feedback.status ?? .pending
                if let d = parseDate(feedback.expectedFixDate) { hasFix = true; fix = d }
            }
        }
    }
}

// MARK: Stats

struct StatsTab: View {
    let projectId: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @State private var period = "month"
    @StateObject private var stats = Query<TaskStatisticsSummaryResponse>()

    var body: some View {
        ScrollView {
            ChipRow(options: ["month", "all"], selected: $period) { L($0 == "month" ? "stats_period_month" : "stats_period_all") }
            QueryView(query: stats) { s in StatsBody(totals: s.totals, members: s.members ?? []) }
        }
        .background(K.bg)
        .query(stats, id: "\(projectId)-\(period)", topics: [.tasks]) {
            try await app.api.getTaskStatistics(workspaceId: ws.id, projectId: projectId, month: period == "month" ? monthKey(Date()) : nil)
        }
    }
}

/// Totals strip, status distribution and per-member list (project and workspace stats).
struct StatsBody: View {
    let totals: TaskStatsTotalsResponse?
    let members: [TaskStatsMemberResponse]
    var body: some View {
        let t = totals
        VStack(alignment: .leading, spacing: 0) {
            MetricStrip(metrics: [
                Metric(label: L("stats_total_tasks"), value: fmtNumber(t?.totalTasks), hue: K.blue, systemImage: "chart.bar"),
                Metric(label: L("stats_done"), value: fmtNumber(t?.done), hue: K.green, systemImage: "checkmark.circle"),
                Metric(label: L("stats_overdue"), value: fmtNumber(t?.totalOverdue), hue: K.rose, systemImage: "exclamationmark.triangle"),
                Metric(label: L("stats_late"), value: fmtHours(t?.totalLate), hue: K.orange, systemImage: "clock"),
                Metric(label: L("stats_bugs"), value: fmtHours(t?.totalBug), hue: K.pink, systemImage: "ladybug"),
                Metric(label: L("stats_cycle"), value: L("stats_cycle_days", fmtNumber(t?.avgCycleDays)), hue: K.violet, systemImage: "arrow.triangle.2.circlepath"),
            ])
            SectionHeader(L("stats_by_status"))
            KCard {
                let counts = [t?.backlog, t?.todo, t?.inProgress, t?.review, t?.done, t?.canceled].map { $0 ?? 0 }
                StatusBar(counts: counts).padding(14)
                ForEach(Array(taskStatuses.enumerated()), id: \.offset) { i, s in
                    HStack { StatusDot(status: s); Text(s.label); Spacer(); Mono("\(counts[i])", color: K.ink) }.padding(.horizontal, 14).padding(.vertical, 5)
                }
                Spacer(minLength: 8)
            }
            .padding(.horizontal, 16)
            if !members.isEmpty {
                SectionHeader(L("stats_by_member"))
                KCard {
                    ForEach(Array(members.sorted { ($0.totalTasks ?? 0) > ($1.totalTasks ?? 0) }.enumerated()), id: \.offset) { i, m in
                        if i > 0 { Divider() }
                        HStack(spacing: 10) {
                            AvatarView(name: m.memberName, url: m.memberAvatar, size: 32, profileId: m.memberId)
                            VStack(alignment: .leading) {
                                Text(m.memberName ?? "")
                                Text("\(L("stats_done")) \(m.done ?? 0)/\(m.totalTasks ?? 0) · \(L("stats_overdue")) \(m.totalOverdue ?? 0) · \(L("stats_estimate")) \(fmtHours(m.totalEstimation))")
                                    .font(.caption).foregroundStyle(K.inkFaint)
                            }
                        }
                        .padding(12)
                    }
                }
                .padding(.horizontal, 16)
            }
        }
        .padding(.bottom, 24)
    }
}

/// Stacked status distribution with 2pt gaps (UI spec §5).
struct StatusBar: View {
    let counts: [Int]
    var body: some View {
        let total = max(1, counts.reduce(0, +))
        GeometryReader { g in
            HStack(spacing: 2) {
                if counts.reduce(0, +) == 0 { Rectangle().fill(K.border) }
                ForEach(Array(taskStatuses.enumerated()), id: \.offset) { i, s in
                    if counts[i] > 0 { Rectangle().fill(K.status(s).dot).frame(width: max(2, (g.size.width - 10) * CGFloat(counts[i]) / CGFloat(total))) }
                }
            }
        }
        .frame(height: 10)
        .clipShape(Capsule())
    }
}
