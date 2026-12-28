import SwiftUI

/// A note, link or file, whatever it belongs to (project or workspace).
struct Resource: Identifiable {
    let id: String, title: String, body: String?, url: String?, meta: String
}

struct ResourceSource {
    let notes: () async throws -> [Resource]
    let links: () async throws -> [Resource]
    let files: () async throws -> [Resource]
    let createNote: (String, String) async throws -> Void
    let updateNote: (String, String, String) async throws -> Void
    let deleteNote: (String) async throws -> Void
    let createLink: (String, String) async throws -> Void
    let deleteLink: (String) async throws -> Void
    let uploadKind: String
    let owner: String?
    let createFile: (UploadedFile) async throws -> Void
    let deleteFile: (String) async throws -> Void
}

/// Notes / Links / Files with create, edit and delete.
struct ResourcesPane: View {
    let key: String
    let source: ResourceSource
    @EnvironmentObject private var app: AppModel
    @State private var tab = "notes"
    @StateObject private var data = Query<[Resource]>()
    @State private var editing: Resource?
    @State private var creating = false
    @State private var importing = false

    var body: some View {
        List {
            ChipRow(options: ["notes", "links", "files"], selected: $tab) { L("res_\($0)") }
                .listRowInsets(EdgeInsets()).listRowBackground(Color.clear)
            Button {
                if tab == "files" { importing = true } else { creating = true }
            } label: { Label(L(tab == "links" ? "res_new_link" : tab == "files" ? "common_upload" : "res_new_note"), systemImage: "plus") }
            if let list = data.data {
                if list.isEmpty { EmptyStateView(text: L("res_empty_\(tab)")) }
                ForEach(list) { r in
                    Button {
                        if tab == "notes" { editing = r } else if let u = r.url.flatMap(URL.init(string:)) { UIApplication.shared.open(u) }
                    } label: {
                        HStack(spacing: 12) {
                            Image(systemName: tab == "links" ? "link" : tab == "files" ? "doc" : "note.text").foregroundStyle(K.accent)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(r.title).foregroundStyle(K.ink)
                                let sub = [tab == "notes" ? String(plainText(r.body).prefix(120)) : (tab == "links" ? r.url : nil), r.meta].compactMap { $0 }.filter { !$0.isEmpty }
                                if !sub.isEmpty { Text(sub.joined(separator: "\n")).font(.caption).foregroundStyle(K.inkFaint).lineLimit(3) }
                            }
                        }
                    }
                    .swipeActions {
                        Button(L("common_delete"), role: .destructive) {
                            Task { await app.run {
                                switch tab {
                                case "links": try await source.deleteLink(r.id)
                                case "files": try await source.deleteFile(r.id)
                                default: try await source.deleteNote(r.id)
                                }
                                await data.reload()
                            } }
                        }
                    }
                }
            } else { LoadingView() }
        }
        .listStyle(.plain)
        .query(data, id: "\(key)-\(tab)", topics: [.resources]) {
            switch tab {
            case "links": return try await source.links()
            case "files": return try await source.files()
            default: return try await source.notes()
            }
        }
        .sheet(isPresented: $creating) {
            if tab == "links" {
                FormSheet(title: L("res_new_link"), fields: [FieldSpec(id: "title", label: L("common_title"), required: true), FieldSpec(id: "url", label: L("common_url"), keyboard: .URL, required: true)]) { v in
                    Task { await app.run { try await source.createLink(v["title"] ?? "", v["url"] ?? ""); await data.reload() } }
                }
            } else {
                FormSheet(title: L("res_new_note"), fields: [FieldSpec(id: "title", label: L("common_title"), required: true), FieldSpec(id: "body", label: L("common_content"), multiline: true)]) { v in
                    Task { await app.run { try await source.createNote(v["title"] ?? "", v["body"] ?? ""); await data.reload() } }
                }
            }
        }
        .sheet(item: $editing) { r in
            FormSheet(title: L("common_edit"), fields: [FieldSpec(id: "title", label: L("common_title"), initial: r.title, required: true), FieldSpec(id: "body", label: L("common_content"), initial: r.body ?? "", multiline: true)]) { v in
                Task { await app.run { try await source.updateNote(r.id, v["title"] ?? "", v["body"] ?? ""); await data.reload() } }
            }
        }
        .fileImporter(isPresented: $importing, allowedContentTypes: [.item]) { r in
            guard case .success(let url) = r, let f = try? PickedFile.read(url) else { return }
            Task { await app.run { try await source.createFile(try await app.upload(f, kind: source.uploadKind, owner: source.owner)); await data.reload() } }
        }
    }
}

struct ProjectResourcesTab: View {
    let projectId: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext

    var body: some View {
        let api = app.api, w = ws.id, p = projectId
        ResourcesPane(key: "project:\(p)", source: ResourceSource(
            notes: { (try await api.listProjectNotes(workspaceId: w, projectId: p, limit: 100).items ?? []).map { Resource(id: $0.id ?? "", title: $0.title ?? "", body: $0.content, url: nil, meta: "\($0.createdBy?.name ?? "") · \(fmtDate($0.updatedAt))") } },
            links: { (try await api.listProjectLinks(workspaceId: w, projectId: p, limit: 100).items ?? []).map { Resource(id: $0.id ?? "", title: $0.title ?? "", body: nil, url: $0.url, meta: $0.createdBy?.name ?? "") } },
            files: { (try await api.listProjectFiles(workspaceId: w, projectId: p, limit: 100).items ?? []).map { Resource(id: $0.id ?? "", title: $0.title ?? $0.fileName ?? "", body: nil, url: $0.fileUrl, meta: "\(formatBytes($0.sizeBytes)) · \(fmtDate($0.createdAt))") } },
            createNote: { t, c in _ = try await api.createProjectNote(workspaceId: w, projectId: p, body: CreateProjectNoteRequest(content: c, title: t)) },
            updateNote: { id, t, c in _ = try await api.updateProjectNote(workspaceId: w, projectId: p, noteId: id, body: UpdateProjectNoteRequest(content: c, title: t)) },
            deleteNote: { try await api.deleteProjectNote(workspaceId: w, projectId: p, noteId: $0) },
            createLink: { t, u in _ = try await api.createProjectLink(workspaceId: w, projectId: p, body: CreateProjectLinkRequest(title: t, url: u)) },
            deleteLink: { try await api.deleteProjectLink(workspaceId: w, projectId: p, linkId: $0) },
            uploadKind: "project_file", owner: p,
            createFile: { f in _ = try await api.createProjectFile(workspaceId: w, projectId: p, body: CreateProjectFileRequest(contentType: f.contentType, fileName: f.fileName, fileUrl: f.fileURL, sizeBytes: f.size, title: f.fileName)) },
            deleteFile: { try await api.deleteProjectFile(workspaceId: w, projectId: p, fileId: $0) }
        ))
    }
}

private let labelColors = ["#3B82F6", "#8B5CF6", "#EC4899", "#F43F5E", "#F97316", "#F59E0B", "#10B981", "#14B8A6", "#06B6D4", "#64748B"]

private struct ProjectSettingsData {
    let members: ListProjectMembersResponse
    let labels: [TaskLabelResponse]
    let feedback: FeedbackSettingsResponse?
    let questions: [ProjectQuestionResponse]
    let history: [ProjectHistoryResponse]
}

extension TaskLabelResponse: Identifiable {}
extension ProjectMemberResponse: Identifiable { var id: String { userId ?? "" } }

struct ProjectSettingsTab: View {
    let projectId: String
    let project: ProjectResponse?
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @StateObject private var data = Query<ProjectSettingsData>()
    @State private var sheet: SheetID?
    /// Picked in "add member"; the role sheet opens once that sheet has closed.
    @State private var pendingMember: String?
    @State private var roleFor: SheetID?
    @State private var memberTarget: ProjectMemberResponse?
    @State private var labelTarget: TaskLabelResponse?
    @State private var confirmDelete = false

    // Same rules as the server (project/authorize.go).
    private var myRole: ProjectRole? {
        guard let me = ws.me?.id else { return nil }
        return data.data?.members.items?.first { $0.userId == me }?.role
    }
    private var canDelete: Bool { ws.isAdmin || myRole == .holder }
    private var canEdit: Bool { canDelete || myRole == .admin }

    var body: some View {
        List {
            if let d = data.data {
                Section(L("settings_workspace_general")) {
                    if canEdit {
                        Button { sheet = SheetID("rename") } label: { KLabeled(L("project_rename"), value: project?.name ?? "") }
                    } else { KLabeled(L("common_name"), value: project?.name ?? "") }
                }
                Section {
                    ForEach(d.members.items ?? []) { m in
                        Button { memberTarget = m } label: {
                            HStack(spacing: 10) {
                                AvatarView(name: m.userName, url: m.userAvatar, size: 32, profileId: m.userId)
                                Text(m.userName ?? "").foregroundStyle(K.ink)
                                Spacer()
                                Text(roleLabel(m.role?.rawValue)).font(.caption).foregroundStyle(K.inkFaint)
                            }
                        }
                    }
                    Button { sheet = SheetID("addMember") } label: { Label(L("project_add_member"), systemImage: "plus") }
                } header: { Text(L("project_members")) }
                Section {
                    if d.labels.isEmpty { Text(L("labels_empty")).foregroundStyle(K.inkFaint) }
                    ForEach(d.labels) { l in Button { labelTarget = l } label: { LabelChip(name: l.name, color: l.color) } }
                    Button { sheet = SheetID("label") } label: { Label(L("project_new_label"), systemImage: "plus") }
                } header: { Text(L("project_labels")) }
                Section {
                    Toggle(L("project_feedback_link"), isOn: Binding(get: { d.feedback?.enabled == true }, set: { on in
                        run { _ = on ? try await app.api.enableProjectFeedback(workspaceId: ws.id, projectId: projectId) : try await app.api.disableProjectFeedback(workspaceId: ws.id, projectId: projectId) }
                    }))
                    if d.feedback?.enabled == true, let token = d.feedback?.token {
                        let link = "\(app.serverURL)/f/\(token)"
                        KShareLink(item: link) { Text(link).font(.caption).lineLimit(1) }
                        Toggle(L("project_feedback_show_timeline"), isOn: Binding(get: { d.feedback?.showModuleTimeline == true }, set: { on in
                            run { _ = try await app.api.setFeedbackShowTimeline(workspaceId: ws.id, projectId: projectId, body: UpdateFeedbackSettingsRequest(showModuleTimeline: on)) }
                        }))
                        Button(L("project_feedback_regenerate")) { run { _ = try await app.api.regenerateFeedbackLink(workspaceId: ws.id, projectId: projectId) } }
                    }
                } header: { Text(L("project_feedback_link")) } footer: { Text(L("project_feedback_link_hint")) }
                Section {
                    ForEach(d.questions, id: \.id) { q in
                        VStack(alignment: .leading, spacing: 4) {
                            Text(q.question ?? "").fontWeight(.medium)
                            // Every answer (one per person); a menu removes one so that person can answer again.
                            let answers = q.answers ?? []
                            if answers.isEmpty { Text(L("project_question_unanswered")).font(.caption).foregroundStyle(K.inkFaint) }
                            ForEach(answers, id: \.id) { a in
                                HStack(alignment: .top) {
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(L("project_question_answered", [a.answeredByName, a.answeredByCompany].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · "))).font(.caption).foregroundStyle(K.inkFaint)
                                        MarkdownText(md: a.answer)
                                    }
                                    Spacer()
                                    Menu {
                                        Button(L("common_delete"), role: .destructive) { run { _ = try await app.api.deleteProjectQuestionAnswer(questionId: q.id ?? "", answerId: a.id ?? "") } }
                                    } label: { Image(systemName: "ellipsis").foregroundStyle(K.inkFaint).padding(6) }
                                }
                                .padding(.top, 4)
                            }
                        }
                        .swipeActions { Button(L("common_delete"), role: .destructive) { run { try await app.api.deleteProjectQuestion(questionId: q.id ?? "") } } }
                    }
                    Button { sheet = SheetID("question") } label: { Label(L("project_new_question"), systemImage: "plus") }
                } header: { Text(L("project_questions")) }
                Section(L("project_history")) {
                    if d.history.isEmpty { Text(L("task_no_history")).foregroundStyle(K.inkFaint) }
                    ForEach(d.history, id: \.id) { h in
                        VStack(alignment: .leading) {
                            Text(L("common_changed_from_to", h.field ?? "", h.oldValue ?? "—", h.newValue ?? "—")).font(.subheadline)
                            Text("\(h.changedBy?.name ?? "") · \(relativeTime(h.createdAt))").font(.caption).foregroundStyle(K.inkFaint)
                        }
                    }
                }
                if ws.isAdmin { Section { Button(L("project_transfer")) { sheet = SheetID("transfer") } } }
                if canDelete { Section { Button(L("project_delete"), role: .destructive) { confirmDelete = true } } }
            } else if let e = data.error {
                ErrorStateView(error: e) { Task { await data.reload() } }
            } else { LoadingView() }
        }
        .listStyle(.insetGrouped)
        .query(data, id: projectId, topics: [.members, .labels, .feedback, .projects]) {
            async let members = app.api.listProjectMembers(workspaceId: ws.id, projectId: projectId, limit: 200, includeAvailable: true)
            async let labels = app.api.listTaskLabels(workspaceId: ws.id, projectId: projectId, limit: 200).items ?? []
            async let fb = try? await app.api.getFeedbackSettings(workspaceId: ws.id, projectId: projectId)
            async let questions = (try? await app.api.listProjectQuestions(workspaceId: ws.id, projectId: projectId)) ?? []
            async let history = (try? await app.api.listProjectUpdateHistory(workspaceId: ws.id, projectId: projectId, limit: 20).items) ?? []
            return try await ProjectSettingsData(members: members, labels: labels, feedback: fb ?? nil, questions: questions, history: history)
        }
        .sheet(item: $sheet, onDismiss: {
            if let uid = pendingMember { pendingMember = nil; roleFor = SheetID(uid) }
        }) { s in
            switch s.id {
            case "rename":
                FormSheet(title: L("project_rename"), fields: [FieldSpec(id: "v", label: L("common_name"), initial: project?.name ?? "", required: true)]) { v in
                    run { _ = try await app.api.updateProject(workspaceId: ws.id, projectId: projectId, body: UpdateProjectRequest(name: v["v"])); app.realtime.invalidate(.projects) }
                }
            case "addMember":
                PickerSheet(title: L("project_add_member"), options: (data.data?.members.availableMembers ?? []).map { Option(value: $0.userId ?? "", label: $0.userName ?? "", avatar: ($0.userName, $0.userAvatar)) }) { uid in
                    pendingMember = uid
                }
            case "transfer":
                TransferSheet(workspaceId: ws.id, projectId: projectId) { app.realtime.invalidate(.projects); router.back() }
            case "label": LabelSheet(label: nil) { name, color in run { _ = try await app.api.createTaskLabel(workspaceId: ws.id, projectId: projectId, body: CreateTaskLabelRequest(color: color, name: name)) } }
            case "question":
                FormSheet(title: L("project_new_question"), fields: [FieldSpec(id: "v", label: L("common_content"), multiline: true, required: true)]) { v in
                    run { _ = try await app.api.createProjectQuestion(workspaceId: ws.id, projectId: projectId, body: CreateProjectQuestionRequest(question: v["v"])) }
                }
            default: EmptyView()
            }
        }
        // Second step of "add member": the role, as on the web (Thành viên / Quản trị viên).
        .sheet(item: $roleFor) { target in
            PickerSheet(title: L("project_member_role"), options: [ProjectRole.member, ProjectRole.admin].map { Option(value: $0.rawValue, label: roleLabel($0.rawValue)) }) { r in
                run { _ = try await app.api.addMemberToProject(workspaceId: ws.id, projectId: projectId, body: AddProjectMemberRequest(role: ProjectRole(rawValue: r), userId: target.id)) }
            }
        }
        .sheet(item: $memberTarget) { m in
            PickerSheet(title: m.userName ?? "", options: ProjectRole.allCases.map { Option(value: $0.rawValue, label: roleLabel($0.rawValue)) } + [Option(value: "", label: L("settings_remove_member"))], selected: m.role?.rawValue) { r in
                run {
                    if r.isEmpty { try await app.api.removeMemberFromProject(workspaceId: ws.id, projectId: projectId, userId: m.userId ?? "") }
                    else { _ = try await app.api.updateProjectMemberRole(workspaceId: ws.id, projectId: projectId, userId: m.userId ?? "", body: UpdateProjectMemberRoleRequest(role: ProjectRole(rawValue: r))) }
                }
            }
        }
        .sheet(item: $labelTarget) { l in
            LabelSheet(label: l, onDelete: { run { try await app.api.deleteTaskLabel(labelId: l.id ?? "") } }) { name, color in
                run { _ = try await app.api.updateTaskLabel(labelId: l.id ?? "", body: UpdateTaskLabelRequest(color: color, name: name)) }
            }
        }
        .confirmationDialog(L("project_delete_confirm"), isPresented: $confirmDelete, titleVisibility: .visible) {
            Button(L("common_delete"), role: .destructive) {
                Task { await app.run { try await app.api.deleteProject(workspaceId: ws.id, projectId: projectId); app.realtime.invalidate(.projects); router.back() } }
            }
        }
    }

    private func run(_ block: @escaping () async throws -> Void) {
        Task { await app.run { try await block(); await data.reload() } }
    }
}

/// Moves the project to another workspace, after showing what moves and who loses access.
private struct TransferSheet: View {
    let workspaceId: String
    let projectId: String
    let onMoved: () -> Void
    @EnvironmentObject private var app: AppModel
    @Environment(\.dismiss) private var dismiss
    @State private var targets: [TransferTargetResponse]?
    @State private var target: String?
    @State private var preview: ProjectTransferPreviewResponse?
    @State private var moving = false

    var body: some View {
        KNavStack {
            List {
                if let targets {
                    if targets.isEmpty { Text(L("project_transfer_none")).foregroundStyle(K.inkFaint) }
                    Section {
                        ForEach(targets, id: \.id) { w in
                            Button { target = w.id } label: {
                                OptionRow(option: Option(value: w.id ?? "", label: w.name ?? "", avatar: (w.name, w.avatar)), checked: w.id == target)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .disabled(moving)
                } else { LoadingView() }
                if target != nil {
                    Section {
                        if let p = preview {
                            Text(L("project_transfer_moves", p.moduleCount ?? 0, p.taskCount ?? 0, p.fileCount ?? 0, p.meetingCount ?? 0, p.quoteCount ?? 0))
                            if let n = p.renumberedQuoteCount, n > 0 { Text(L("project_transfer_renumbered", n)) }
                            if let m = p.leavingMembers, !m.isEmpty {
                                Text(L("project_transfer_leaving", m.map { $0.userName ?? "" }.joined(separator: ", "))).foregroundStyle(K.danger)
                            }
                        } else { ProgressView() }
                    }
                    Section {
                        Button(L("project_transfer_confirm")) { move() }.disabled(preview == nil || moving)
                    }
                }
            }
            .navigationTitle(L("project_transfer"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
            }
            .task {
                if await !app.run({ targets = try await app.api.listTransferTargets(workspaceId: workspaceId).items ?? [] }) { dismiss() }
            }
            .task(id: target) {
                preview = nil
                guard let id = target else { return }
                let ok = await app.run {
                    let p = try await app.api.previewTransfer(workspaceId: workspaceId, projectId: projectId, targetWorkspaceId: id)
                    if target == id { preview = p }
                }
                if !ok, target == id { target = nil }
            }
        }
        .kDetents(.medium, .large)
    }

    private func move() {
        moving = true
        Task {
            let ok = await app.run { _ = try await app.api.transferProject(workspaceId: workspaceId, projectId: projectId, body: TransferProjectRequest(targetWorkspaceId: target)) }
            moving = false
            if ok { dismiss(); onMoved() }
        }
    }
}

private struct LabelSheet: View {
    let label: TaskLabelResponse?
    var onDelete: (() -> Void)?
    let onSave: (String, String) -> Void
    @State private var name = ""
    @State private var color = labelColors[0]
    @Environment(\.dismiss) private var dismiss
    var body: some View {
        KNavStack {
            Form {
                TextField(L("common_name"), text: $name)
                Section(L("label_color")) {
                    LazyVGrid(columns: Array(repeating: GridItem(.flexible()), count: 5)) {
                        ForEach(labelColors, id: \.self) { c in
                            Circle().fill(Color(hexString: c) ?? .gray).frame(width: 32, height: 32)
                                .overlay(Circle().stroke(K.ink, lineWidth: color == c ? 2 : 0))
                                .onTapGesture { color = c }
                                .accessibilityLabel(c)
                        }
                    }
                    LabelChip(name: name.isEmpty ? L("label_color") : name, color: color)
                }
                if let onDelete { Button(L("common_delete"), role: .destructive) { onDelete(); dismiss() } }
            }
            .navigationTitle(L(label == nil ? "project_new_label" : "common_edit")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) { Button(L("common_save")) { onSave(name, color); dismiss() }.disabled(name.isEmpty) }
            }
            .onAppear { name = label?.name ?? ""; color = label?.color ?? labelColors[0] }
        }
    }
}
