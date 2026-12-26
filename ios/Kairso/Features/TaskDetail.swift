import PhotosUI
import SwiftUI
import UniformTypeIdentifiers

/// Everything the detail screen shows besides comments.
private struct TaskBundle {
    let task: TaskResponse
    let projectName: String?
    let modules: [ModuleResponse]
    let labels: [TaskLabelResponse]
    let subtasks: [TaskResponse]
    let parent: TaskResponse?
}

struct TaskDetailView: View {
    let taskId: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @StateObject private var bundle = Query<TaskBundle>()
    @StateObject private var comments = Query<[TaskCommentResponse]>()
    @State private var tab = 0
    @State private var sheet: SheetID?
    @State private var confirmDelete = false
    @State private var startDate = Date()
    @State private var dueDate = Date()

    var body: some View {
        Group {
            if let b = bundle.data {
                content(b)
            } else if let e = bundle.error as? APIError, e.status == 404 {
                EmptyStateView(text: L("task_not_found"))
            } else if let e = bundle.error {
                ErrorStateView(error: e) { Task { await bundle.reload() } }
            } else {
                LoadingView()
            }
        }
        .navigationTitle(bundle.data?.task.code ?? L("task_title"))
        .navigationBarTitleDisplayMode(.inline)
        .query(bundle, id: taskId, topics: [.tasks, .labels, .modules]) { try await load() }
        .query(comments, id: taskId, topics: [.comments]) { try await app.api.listTaskComments(taskId: taskId) }
    }

    private func load() async throws -> TaskBundle {
        let t = try await app.api.getTask(taskId: taskId)
        let pid = t.projectId ?? ""
        async let modules = (try? await app.api.allModules(pid)) ?? []
        async let labels = (try? await app.api.listTaskLabels(workspaceId: ws.id, projectId: pid, limit: 200).items) ?? []
        async let subs = (try? await app.api.allProjectTasks(ws.id, pid, archived: nil, parentId: taskId)) ?? []
        async let parent: TaskResponse? = t.parentId != nil ? try? await app.api.getTask(taskId: t.parentId!) : nil
        async let project = try? await app.api.getProjectOverviews(workspaceId: ws.id, projectIds: pid).items?.first?.project?.name
        return await TaskBundle(task: t, projectName: project ?? nil, modules: modules, labels: labels, subtasks: subs, parent: parent)
    }

    /// PATCH with explicit nulls (the API tells "not sent" from "null" to clear a field).
    private func patch(_ fields: [String: JSONValue]) {
        Task {
            await app.run {
                try await app.client.sendRaw("PATCH", "/v1/tasks/\(seg(taskId))", body: fields)
                await bundle.reload()
                app.realtime.invalidate(.tasks)
            }
        }
    }

    @ViewBuilder
    private func content(_ b: TaskBundle) -> some View {
        let t = b.task
        List {
            Section {
                if let p = b.parent {
                    Button { router.go(.task(p.id ?? "")) } label: {
                        HStack(spacing: 4) {
                            Text(L("task_parent") + ":").font(.caption).foregroundStyle(K.inkFaint)
                            Mono(p.code ?? "", color: K.accentInk)
                            Text(p.title ?? "").font(.caption).foregroundStyle(K.inkMuted).lineLimit(1)
                        }
                    }
                }
                Button { sheet = SheetID("title") } label: {
                    Text(t.title ?? "").font(.title3.weight(.semibold)).foregroundStyle(K.ink).multilineTextAlignment(.leading)
                }
                if let name = b.projectName { Text(name).font(.caption).foregroundStyle(K.inkFaint) }
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        Button { sheet = SheetID("status") } label: { StatusChip(status: t.status) }
                        Button { sheet = SheetID("priority") } label: {
                            if let l = priorityLevel(t.priority) { PriorityTag(level: l, showLabel: true) } else { Pill(text: L("priority_none"), hue: K.blue) }
                        }
                        if t.isOverdue { Pill(text: L("task_overdue"), hue: K.rose, dot: true) }
                        if t.archived == true { Pill(text: L("tasks_tab_archived"), hue: K.amber) }
                        if (t.linkedFeedbackCount ?? 0) > 0 { Pill(text: L("task_feedback_linked", t.linkedFeedbackCount ?? 0), hue: K.pink) }
                    }
                }
                .buttonStyle(.plain)
            }
            Section {
                row(L("task_workers"), "workers") {
                    let w = t.workers ?? []
                    if w.isEmpty { Text(L("task_unassigned")).foregroundStyle(K.inkFaint) }
                    AvatarGroup(people: w.map { ($0.user?.name, $0.user?.avatar) }, size: 24)
                    if w.count == 1 { Text(w[0].user?.name ?? "").lineLimit(1) }
                }
                row(L("task_fault_holders"), "faults") {
                    let f = t.faultHolders ?? []
                    if f.isEmpty { Text("—").foregroundStyle(K.inkFaint) }
                    AvatarGroup(people: f.map { ($0.user?.name, $0.user?.avatar) }, size: 24)
                }
                row(L("task_module"), "module") { Text(b.modules.first { $0.id == t.moduleId }?.name ?? "—") }
                row(L("task_labels"), "labels") {
                    if (t.labels ?? []).isEmpty { Text("—").foregroundStyle(K.inkFaint) }
                    ForEach(t.labels ?? [], id: \.id) { LabelChip(name: $0.name, color: $0.color) }
                }
                row(L("task_start"), "start") { Mono(fmtDate(t.startDate), color: K.ink, size: 14) }
                row(L("task_due"), "due") { Mono(fmtDate(t.endDate), color: t.isOverdue ? K.danger : K.ink, size: 14) }
                row(L("task_estimate"), "estimate") { Mono((t.estimation ?? 0) > 0 ? hoursShort(t.estimation) : "—", color: K.ink, size: 14) }
                if (t.returnCount ?? 0) > 0 { PropertyRow(label: L("task_returns")) { Mono("\(t.returnCount ?? 0)", color: K.danger, size: 14) }.listRowInsets(EdgeInsets()) }
            }
            Section(L("task_description")) {
                Button { sheet = SheetID("description") } label: {
                    if (t.description ?? "").isEmpty { Text(L("task_description_empty")).foregroundStyle(K.inkFaint) }
                    else { MarkdownText(md: t.description).foregroundStyle(K.ink).frame(maxWidth: .infinity, alignment: .leading) }
                }
                .buttonStyle(.plain)
            }
            Section {
                Picker("", selection: $tab) {
                    Text(L("task_comments")).tag(0)
                    Text(L("task_subtasks")).tag(1)
                    Text(L("task_attachments")).tag(2)
                    Text(L("common_history")).tag(3)
                    Text(L("task_feedback")).tag(4)
                }
                .pickerStyle(.segmented)
                .listRowBackground(Color.clear)
                .listRowInsets(EdgeInsets())
                switch tab {
                case 0:
                    if let list = comments.data {
                        if list.isEmpty { Text(L("task_no_comments")).foregroundStyle(K.inkFaint) }
                        ForEach(list, id: \.id) { CommentRow(taskId: taskId, comment: $0) { Task { await comments.reload() } } }
                    } else { ProgressView() }
                case 1:
                    ForEach(b.subtasks, id: \.id) { s in Button { router.go(.task(s.id ?? "")) } label: { TaskRow(task: s) }.buttonStyle(.plain) }
                    if b.subtasks.isEmpty { Text(L("task_no_subtasks")).foregroundStyle(K.inkFaint) }
                    Button { sheet = SheetID("subtask") } label: { Label(L("task_add_subtask"), systemImage: "plus") }
                case 2: AttachmentsSection(taskId: taskId)
                case 3: HistorySection(taskId: taskId)
                default: TaskFeedbackSection(taskId: taskId)
                }
            }
        }
        .listStyle(.insetGrouped)
        .refreshable { await bundle.reload(); await comments.reload() }
        .safeAreaInset(edge: .bottom) { if tab == 0 { CommentComposer(taskId: taskId) { Task { await comments.reload() } } } }
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Menu {
                    KShareLink(item: "\(app.serverURL)/projects/\(t.projectId ?? "")/tasks/\(t.id ?? "")?ws=\(ws.id)") { Label(L("task_copy_link"), systemImage: "link") }
                    Button { patch(["archived": .bool(t.archived != true)]) } label: {
                        Label(L(t.archived == true ? "task_unarchive" : "task_archive"), systemImage: "archivebox")
                    }
                    Button(role: .destructive) { confirmDelete = true } label: { Label(L("common_delete"), systemImage: "trash") }
                } label: { Image(systemName: "ellipsis.circle") }
            }
        }
        .confirmationDialog(L("task_delete_confirm"), isPresented: $confirmDelete, titleVisibility: .visible) {
            Button(L("common_delete"), role: .destructive) {
                Task { await app.run { try await app.api.deleteTask(taskId: taskId); app.realtime.invalidate(.tasks); router.back() } }
            }
        }
        .sheet(item: $sheet) { s in sheetContent(s.id, b) }
    }

    private func row<C: View>(_ label: String, _ key: String, @ViewBuilder content: @escaping () -> C) -> some View {
        Button { sheet = SheetID(key) } label: { PropertyRow(label: label, content: content).foregroundStyle(K.ink) }
            .buttonStyle(.plain)
            .listRowInsets(EdgeInsets())
    }

    @ViewBuilder
    private func sheetContent(_ key: String, _ b: TaskBundle) -> some View {
        let t = b.task
        switch key {
        case "title":
            FormSheet(title: L("common_title"), fields: [FieldSpec(id: "v", label: L("common_title"), initial: t.title ?? "", multiline: true, required: true)]) { patch(["title": .string($0["v"] ?? "")]) }
        case "description":
            FormSheet(title: L("task_description"), fields: [FieldSpec(id: "v", label: L("task_description"), initial: t.description ?? "", multiline: true)]) { v in
                let d = v["v"] ?? ""
                patch(["description": d.isEmpty ? .null : .string(d)])
            }
        case "estimate":
            FormSheet(title: L("task_estimate"), fields: [FieldSpec(id: "v", label: L("task_estimate_hours"), initial: "\(t.estimation ?? 0)", keyboard: .numberPad)]) {
                patch(["estimation": .number(Double(Int($0["v"] ?? "") ?? 0))])
            }
        case "status": StatusPicker(current: t.status) { patch(["status": .string($0.rawValue)]) }
        case "priority": PriorityPicker(current: priorityLevel(t.priority)) { patch(["priority": .number(Double(priorityToAPI($0)))]) }
        case "start", "due":
            DateSheet(title: L(key == "start" ? "task_start" : "task_due"), initial: parseDate(key == "start" ? t.startDate : t.endDate)) { d in
                patch([key == "start" ? "startDate" : "endDate": d.map { .string(isoDay($0)) } ?? .null])
            }
        case "module":
            PickerSheet(title: L("task_module"), options: [Option(value: "", label: L("tasks_no_module"))] + b.modules.map { Option(value: $0.id ?? "", label: $0.name ?? "") }, selected: t.moduleId ?? "") {
                patch(["moduleId": $0.isEmpty ? .null : .string($0)])
            }
        case "labels":
            MultiPickerSheet(title: L("task_labels"), options: b.labels.map { Option(value: $0.id ?? "", label: $0.name ?? "") }, onDone: { chosen in
                let before = Set((t.labels ?? []).compactMap(\.id))
                Task {
                    await app.run {
                        for id in chosen.subtracting(before) { try await app.api.attachLabelToTask(taskId: taskId, labelId: id) }
                        for id in before.subtracting(chosen) { try await app.api.detachLabelFromTask(taskId: taskId, labelId: id) }
                        await bundle.reload()
                    }
                }
            }, chosen: Set((t.labels ?? []).compactMap(\.id)))
        case "workers", "faults":
            let isWorkers = key == "workers"
            PeopleSheet(
                title: L(isWorkers ? "task_workers" : "task_fault_holders"),
                addLabel: L(isWorkers ? "task_add_worker" : "task_add_fault_holder"),
                people: isWorkers ? (t.workers ?? []).map { ($0.user, $0.weight) } : (t.faultHolders ?? []).map { ($0.user, $0.weight) },
                onAdd: { uid in
                    Task { await app.run {
                        if isWorkers { _ = try await app.api.assignWorkerToTask(taskId: taskId, userId: uid, body: AssignTaskWorkerRequest()) }
                        else { _ = try await app.api.assignFaultHolderToTask(taskId: taskId, userId: uid, body: AssignTaskFaultHolderRequest()) }
                        await bundle.reload()
                    } }
                },
                onRemove: { uid in
                    Task { await app.run {
                        if isWorkers { try await app.api.removeWorkerFromTask(taskId: taskId, userId: uid) } else { try await app.api.removeFaultHolderFromTask(taskId: taskId, userId: uid) }
                        await bundle.reload()
                    } }
                }
            )
        case "subtask":
            CreateTaskSheet(projectId: t.projectId ?? "", parentId: taskId, modules: b.modules, initialModuleId: t.moduleId) { _ in Task { await bundle.reload() } }
        default: EmptyView()
        }
    }
}

/// Pick a date or clear it.
struct DateSheet: View {
    let title: String
    let initial: Date?
    var clearable = true
    let onPick: (Date?) -> Void
    @State private var date = Date()
    @Environment(\.dismiss) private var dismiss
    var body: some View {
        KNavStack {
            DatePicker(title, selection: $date, displayedComponents: .date).datePickerStyle(.graphical).padding()
                .navigationTitle(title).navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                    ToolbarItem(placement: .confirmationAction) { Button(L("common_select")) { onPick(date); dismiss() } }
                    if clearable { ToolbarItem(placement: .bottomBar) { Button(L("common_clear"), role: .destructive) { onPick(nil); dismiss() } } }
                }
        }
        .kDetents(.large)
        .onAppear { date = initial ?? Date() }
    }
}

/// Current people on the task with remove buttons, plus "add" through the member picker.
private struct PeopleSheet: View {
    let title: String
    let addLabel: String
    let people: [(UserSummary?, Int?)]
    let onAdd: (String) -> Void
    let onRemove: (String) -> Void
    @State private var picking = false
    @EnvironmentObject private var router: Router
    @Environment(\.dismiss) private var dismiss
    var body: some View {
        KNavStack {
            List {
                ForEach(Array(people.enumerated()), id: \.offset) { _, p in
                    HStack {
                        Button { dismiss(); router.go(.profile(p.0?.id ?? "")) } label: { AvatarView(name: p.0?.name, url: p.0?.avatar, size: 32) }
                            .buttonStyle(.borderless).accessibilityLabel(L("profile_view_of", p.0?.name ?? ""))
                        VStack(alignment: .leading) {
                            Text(p.0?.name ?? "")
                            if let w = p.1, w > 0 { Text(L("task_weight", w)).font(.caption).foregroundStyle(K.inkFaint) }
                        }
                        Spacer()
                        Button { onRemove(p.0?.id ?? ""); dismiss() } label: { Image(systemName: "xmark.circle.fill").foregroundStyle(K.inkFaint) }
                            .buttonStyle(.plain).accessibilityLabel(L("common_delete"))
                    }
                }
                Button { picking = true } label: { Label(addLabel, systemImage: "plus") }
            }
            .navigationTitle(title).navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button(L("common_done")) { dismiss() } } }
            .sheet(isPresented: $picking) {
                MemberPicker(title: addLabel, exclude: Set(people.compactMap { $0.0?.id })) { id, _ in onAdd(id); dismiss() }
            }
        }
        .kDetents(.medium, .large)
    }
}

private struct CommentRow: View {
    let taskId: String
    let comment: TaskCommentResponse
    let onChanged: () -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @State private var editing = false
    @State private var deleting = false

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            AvatarView(name: comment.authorName, url: comment.authorAvatar, size: 30, profileId: comment.authorId)
            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 6) {
                    Text(comment.authorName ?? "").font(.subheadline.weight(.semibold))
                    Text(relativeTime(comment.createdAt)).font(.caption).foregroundStyle(K.inkFaint)
                    if comment.updatedAt != nil, comment.updatedAt != comment.createdAt { Text(L("task_comment_edited")).font(.caption).foregroundStyle(K.inkFaint) }
                }
                MarkdownText(md: comment.content).font(.body)
                ForEach(comment.attachments ?? [], id: \.id) { a in
                    if let u = URL(string: a.fileUrl ?? "") {
                        Link(destination: u) { Label(a.fileName ?? "", systemImage: "doc").font(.caption) }
                    }
                }
            }
        }
        .contextMenu {
            if comment.authorId == ws.me?.id {
                Button { editing = true } label: { Label(L("common_edit"), systemImage: "pencil") }
                Button(role: .destructive) { deleting = true } label: { Label(L("common_delete"), systemImage: "trash") }
            }
        }
        .sheet(isPresented: $editing) {
            FormSheet(title: L("common_edit"), fields: [FieldSpec(id: "v", label: L("common_content"), initial: comment.content ?? "", multiline: true, required: true)]) { v in
                Task { await app.run { _ = try await app.api.editTaskComment(taskId: taskId, commentId: comment.id ?? "", body: UpdateTaskCommentRequest(content: v["v"])); onChanged() } }
            }
        }
        .confirmationDialog(L("task_comment_delete_confirm"), isPresented: $deleting, titleVisibility: .visible) {
            Button(L("common_delete"), role: .destructive) {
                Task { await app.run { try await app.api.deleteTaskComment(taskId: taskId, commentId: comment.id ?? ""); onChanged() } }
            }
        }
    }
}

private struct CommentComposer: View {
    let taskId: String
    let onSent: () -> Void
    @EnvironmentObject private var app: AppModel
    @State private var text = ""
    @State private var files: [PickedFile] = []
    @State private var importing = false
    @State private var busy = false

    var body: some View {
        VStack(spacing: 4) {
            if !files.isEmpty {
                ScrollView(.horizontal) { HStack { ForEach(files.indices, id: \.self) { Pill(text: files[$0].name, hue: K.blue) } } }.padding(.horizontal, 12)
            }
            HStack(alignment: .bottom, spacing: 8) {
                Button { importing = true } label: { Image(systemName: "paperclip").font(.title3) }.accessibilityLabel(L("task_attachments"))
                KMultiField(L("task_comment_hint"), text: $text, lines: 1...5)
                    .padding(8).background(K.surface, in: RoundedRectangle(cornerRadius: 10)).overlay(RoundedRectangle(cornerRadius: 10).stroke(K.border))
                if busy { ProgressView() } else {
                    Button {
                        busy = true
                        Task {
                            await app.run {
                                var atts: [CreateTaskCommentAttachment] = []
                                for f in files {
                                    let u = try await app.upload(f, kind: "task_comment_file", owner: taskId)
                                    atts.append(CreateTaskCommentAttachment(contentType: u.contentType, fileName: u.fileName, fileUrl: u.fileURL, sizeBytes: u.size))
                                }
                                _ = try await app.api.addTaskComment(taskId: taskId, body: CreateTaskCommentRequest(attachments: atts.isEmpty ? nil : atts, content: text.trimmingCharacters(in: .whitespacesAndNewlines)))
                                text = ""; files = []; onSent()
                            }
                            busy = false
                        }
                    } label: { Image(systemName: "paperplane.fill").font(.title3) }
                    .disabled(text.trimmingCharacters(in: .whitespaces).isEmpty && files.isEmpty)
                    .accessibilityLabel(L("common_send"))
                }
            }
            .padding(.horizontal, 12).padding(.vertical, 8)
        }
        .background(.bar)
        .fileImporter(isPresented: $importing, allowedContentTypes: [.item], allowsMultipleSelection: true) { r in
            if case .success(let urls) = r { files += urls.compactMap { try? PickedFile.read($0) } }
        }
    }
}

private struct AttachmentsSection: View {
    let taskId: String
    @EnvironmentObject private var app: AppModel
    @StateObject private var list = Query<[TaskAttachmentResponse]>()
    @State private var importing = false
    @State private var busy = false
    var body: some View {
        Group {
            if let items = list.data {
                if items.isEmpty { Text(L("task_no_attachments")).foregroundStyle(K.inkFaint) }
                ForEach(items, id: \.id) { a in
                    HStack {
                        if let u = URL(string: a.fileUrl ?? "") {
                            Link(destination: u) {
                                VStack(alignment: .leading) {
                                    Label(a.fileName ?? "", systemImage: "doc")
                                    Text([formatBytes(a.sizeBytes), a.uploaderName, fmtDate(a.createdAt)].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                                }
                            }
                        }
                        Spacer()
                        Button(role: .destructive) {
                            Task { await app.run { try await app.api.deleteTaskAttachment(taskId: taskId, attachmentId: a.id ?? ""); await list.reload() } }
                        } label: { Image(systemName: "trash") }.buttonStyle(.borderless)
                    }
                }
            } else { ProgressView() }
            Button { importing = true } label: { Label(L(busy ? "common_uploading" : "common_upload"), systemImage: "paperclip") }.disabled(busy)
        }
        .query(list, id: taskId, topics: [.tasks]) { try await app.api.listTaskAttachments(taskId: taskId) }
        .fileImporter(isPresented: $importing, allowedContentTypes: [.item]) { r in
            guard case .success(let url) = r, let f = try? PickedFile.read(url) else { return }
            busy = true
            Task {
                await app.run {
                    let u = try await app.upload(f, kind: "task_file", owner: taskId)
                    _ = try await app.api.addTaskAttachment(taskId: taskId, body: CreateTaskAttachmentRequest(contentType: u.contentType, fileName: u.fileName, fileUrl: u.fileURL, sizeBytes: u.size))
                    await list.reload()
                }
                busy = false
            }
        }
    }
}

private struct HistorySection: View {
    let taskId: String
    @EnvironmentObject private var app: AppModel
    @StateObject private var list = Query<[TaskHistoryResponse]>()
    var body: some View {
        Group {
            if let items = list.data {
                if items.isEmpty { Text(L("task_no_history")).foregroundStyle(K.inkFaint) }
                ForEach(items, id: \.id) { h in
                    HStack(alignment: .top) {
                        AvatarView(name: h.changedBy?.name, url: h.changedBy?.avatar, size: 26, profileId: h.changedBy?.id)
                        VStack(alignment: .leading) {
                            Text(L("common_changed_from_to", h.field ?? "", h.oldValue.flatMap { $0.isEmpty ? nil : $0 } ?? "—", h.newValue.flatMap { $0.isEmpty ? nil : $0 } ?? "—")).font(.subheadline)
                            Text("\(h.changedBy?.name ?? "") · \(relativeTime(h.createdAt))").font(.caption).foregroundStyle(K.inkFaint)
                        }
                    }
                }
            } else { ProgressView() }
        }
        .query(list, id: taskId, topics: [.tasks]) { try await app.api.listTaskUpdateHistory(taskId: taskId, limit: 100).items ?? [] }
    }
}

private struct TaskFeedbackSection: View {
    let taskId: String
    @EnvironmentObject private var app: AppModel
    @StateObject private var list = Query<[ProjectFeedbackResponse]>()
    var body: some View {
        Group {
            if let items = list.data {
                if items.isEmpty { Text(L("feedback_empty")).foregroundStyle(K.inkFaint) }
                ForEach(items, id: \.id) { f in
                    VStack(alignment: .leading, spacing: 4) {
                        HStack { Mono(f.code ?? ""); Spacer(); Pill(text: feedbackStatusLabel(f.status), hue: K.feedback(f.status)) }
                        Text(f.content ?? "")
                        Text([f.submitterName, fmtDate(f.createdAt)].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                    }
                }
            } else { ProgressView() }
        }
        .query(list, id: taskId, topics: [.feedback]) { try await app.api.listTaskFeedbacks(taskId: taskId) }
    }
}
