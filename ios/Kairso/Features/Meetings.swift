import SwiftUI

struct MeetingsView: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @State private var search = ""
    @StateObject private var list = Paged<MeetingMinutesResponse>()
    @StateObject private var projects = Query<[String: String]>()

    var body: some View {
        List {
            if list.items.isEmpty, !list.loading { EmptyStateView(text: L("meetings_empty"), systemImage: "doc.text") }
            ForEach(list.items, id: \.id) { m in
                Button { router.go(.meeting(m.id ?? "")) } label: {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(m.title ?? "").foregroundStyle(K.ink)
                        Text([fmtDate(m.meetingDate), projects.data?[m.projectId ?? ""], m.location, L("meeting_items_count", m.items?.count ?? 0)].compactMap { $0 }.joined(separator: " · "))
                            .font(.caption).foregroundStyle(K.inkFaint)
                    }
                }
            }
            if list.hasMore { Button(L("common_load_more")) { Task { await list.loadMore() } } }
        }
        .searchable(text: $search, prompt: L("common_search"))
        .navigationTitle(L("meetings_title"))
        .toolbar { ToolbarItem(placement: .primaryAction) { Button { router.go(.meeting("new")) } label: { Image(systemName: "plus") }.accessibilityLabel(L("meetings_new")) } }
        .refreshable { await list.reload() }
        .paged(list, id: "\(ws.id)-\(search)", topics: [.meetings]) { page in
            let r = try await app.api.listMeetings(workspaceId: ws.id, q: search.isEmpty ? nil : search, limit: 30, page: page)
            return (r.items ?? [], r.hasMore ?? false)
        }
        .query(projects, id: ws.id) { Dictionary((try await app.api.allProjects(ws.id)).map { ($0.id ?? "", $0.name ?? "") }, uniquingKeysWith: { a, _ in a }) }
    }
}

/// Create (`meetingId == "new"`) or edit meeting minutes.
struct MeetingDetailView: View {
    let meetingId: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @StateObject private var meeting = Query<MeetingMinutesResponse?>()
    @StateObject private var projects = Query<[ProjectResponse]>()
    @StateObject private var members = Query<[WorkspaceMemberResponse]>()
    @StateObject private var editing = MeetingEditing()
    @Environment(\.scenePhase) private var scenePhase
    @State private var editingItem: SheetID?
    @State private var addingTo: SheetID?
    @State private var typingFor: String?
    @State private var share: SharedFile?
    @State private var confirmDelete = false
    @State private var confirmDiscard = false

    private var isNew: Bool { editing.meetingId == nil }
    private var title: String { editing.draft.title }
    private var date: Binding<Date> {
        Binding(get: { parseDate(editing.draft.date) ?? Date() }, set: { editing.draft.date = dayKey($0) })
    }

    var body: some View {
        Form {
            if !editing.loaded { LoadingView() } else {
                Section {
                    TextField(L("common_title"), text: $editing.draft.title)
                    DatePicker(L("meeting_date"), selection: date, displayedComponents: .date)
                    TextField(L("meeting_location"), text: $editing.draft.location)
                    Picker(L("meeting_project"), selection: $editing.draft.projectId) {
                        Text(L("common_none")).tag("")
                        ForEach(projects.data ?? [], id: \.id) { Text($0.name ?? "").tag($0.id ?? "") }
                    }
                }
                participants(L("meeting_attendees"), $editing.draft.attendees, key: "attendees")
                participants(L("meeting_recorders"), $editing.draft.recorders, key: "recorders")
                Section(L("meeting_summary")) { KMultiField(L("meeting_summary"), text: $editing.draft.summary, lines: 3...10) }
                ForEach([MeetingSection.deployed, .planned, .backlog], id: \.self) { section in
                    itemsSection(section)
                }
                if let sigs = editing.meeting?.signatures, !sigs.isEmpty {
                    Section(L("meeting_signatures")) {
                        ForEach(sigs, id: \.role) { s in KLabeled(s.name ?? "", value: signatureText(s)) }
                    }
                }
            }
        }
        .safeAreaInset(edge: .bottom) { if editing.loaded { statusBar } }
        .navigationTitle(isNew ? L("meetings_new") : (title.isEmpty ? L("meetings_title") : title))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button(L("common_save")) {
                    Task { if await editing.save() { app.toast = L("common_saved") } else if let e = editing.error { app.toast = app.describe(e) } }
                }
                .disabled(!editing.pending || editing.state == .saving || title.trimmingCharacters(in: .whitespaces).isEmpty)
            }
            if !isNew {
                ToolbarItem(placement: .primaryAction) {
                    Menu {
                        Button(L("common_export_pdf")) { export(pdf: true) }
                        Button(L("common_export_excel")) { export(pdf: false) }
                        ForEach([("preparer", "sign_preparer"), ("controller", "sign_controller")], id: \.0) { role, label in
                            let signed = (editing.meeting?.signatures ?? []).contains { $0.role == role && $0.userId == ws.me?.id }
                            Button(L(signed ? "sign_remove" : label)) {
                                Task { await app.run {
                                    let id = try await synced()
                                    editing.receive(signed ? try await app.api.unsignMeeting(meetingId: id, role: role) : try await app.api.signMeeting(meetingId: id, role: role))
                                } }
                            }
                        }
                        Button(L("common_delete"), role: .destructive) { confirmDelete = true }
                    } label: { Image(systemName: "ellipsis.circle") }
                }
            }
        }
        .onAppear { editing.start(app: app, wsId: ws.id, userId: ws.me?.id ?? "", meetingId: meetingId == "new" ? nil : meetingId) }
        .onDisappear { editing.leave() }
        .onValueChange(of: scenePhase) { if $0 == .background { editing.flush() } }
        .query(meeting, id: editing.meetingId, topics: [.meetings]) {
            guard let id = editing.meetingId else { return nil }
            return try await app.api.getMeeting(meetingId: id)
        }
        .onValueChange(of: meeting.data ?? nil) { if let m = $0 { editing.receive(m) } }
        .query(projects, id: ws.id) { try await app.api.allProjects(ws.id) }
        .query(members, id: ws.id) { try await app.api.allMembers(ws.id) }
        .sheet(item: $share) { ShareSheet(items: [$0.url]) }
        .sheet(item: $editingItem) { s in itemSheet(s.id) }
        .sheet(item: $addingTo) { s in
            PickerSheet(title: L("meeting_add_person"), options: personOptions()) { id in addPerson(id, to: s.id) }
        }
        .confirmationDialog(L("common_confirm_delete"), isPresented: $confirmDelete, titleVisibility: .visible) {
            Button(L("common_delete"), role: .destructive) {
                Task { await app.run { try await app.api.deleteMeeting(meetingId: editing.meetingId ?? ""); editing.forget(); app.realtime.invalidate(.meetings); router.back() } }
            }
        }
    }

    @ViewBuilder private var statusBar: some View {
        let failed = editing.state == .failed
        let key = failed ? "meeting_draft_failed"
            : editing.pending && editing.signed ? "meeting_draft_signed"
            : editing.pending && title.trimmingCharacters(in: .whitespaces).isEmpty ? "meeting_draft_need_title"
            : editing.pending || editing.state == .saving ? "meeting_draft_saving"
            : editing.draft.hasIncompleteRow ? "meeting_draft_empty_row"
            : isNew ? "meeting_draft_hint" : "meeting_draft_saved"
        HStack(spacing: 12) {
            Text((editing.restored && editing.localOnly && !failed ? L("meeting_draft_restored") + " " : "") + L(key))
                .font(.footnote).foregroundStyle(failed ? K.danger : K.inkMuted)
                .frame(maxWidth: .infinity, alignment: .leading)
            if editing.localOnly {
                Button(L("meeting_draft_discard"), role: .destructive) { confirmDiscard = true }
                    .font(.footnote)
                    .confirmationDialog(L("meeting_draft_discard_confirm"), isPresented: $confirmDiscard, titleVisibility: .visible) {
                        Button(L("meeting_draft_discard"), role: .destructive) { editing.discard() }
                    }
            }
        }
        .padding(.horizontal, 16).padding(.vertical, 8)
        .background(.bar)
    }

    /// Exports and signatures work on what the server has.
    private func synced() async throws -> String {
        if !editing.signed, editing.pending, !(await editing.save()) { throw editing.error ?? CancellationError() }
        return editing.meetingId ?? ""
    }

    private func personOptions() -> [Option<String>] {
        let typed = Option(value: "", label: L("meeting_person_name"), systemImage: "plus")
        let people: [Option<String>] = (members.data ?? []).map { m in
            Option(value: m.userId ?? "", label: m.userName ?? "", avatar: (m.userName, m.userAvatar))
        }
        return [typed] + people
    }

    private func addPerson(_ id: String, to key: String) {
        if id.isEmpty {
            typingFor = key
            return
        }
        let name = members.data?.first { $0.userId == id }?.userName
        let p = MeetingParticipant(kind: .user, name: name, userId: id)
        if key == "attendees" { editing.draft.attendees.append(p) } else { editing.draft.recorders.append(p) }
    }

    /// A row by its id, so an update from the server can never redirect an edit to another row.
    private func row(_ id: String?) -> Binding<MeetingItem> {
        Binding(
            get: { editing.draft.items.first { $0.id == id } ?? MeetingItem() },
            set: { v in if let i = editing.draft.items.firstIndex(where: { $0.id == id }) { editing.draft.items[i] = v } })
    }

    private func itemsSection(_ section: MeetingSection) -> some View {
        Section {
            ForEach(editing.draft.items.filter { ($0.section ?? .planned) == section }, id: \.id) { it in
                MeetingItemRow(item: it, onToggle: { row(it.id).wrappedValue.status = it.status == .done ? .open : .done }, onEdit: { editingItem = SheetID(it.id ?? "") })
                    .swipeActions { Button(L("common_delete"), role: .destructive) { editing.draft.items.removeAll { $0.id == it.id } } }
            }
            Button {
                let id = UUID().uuidString.lowercased()
                editing.draft.items.append(MeetingItem(id: id, section: section, status: .open))
                editingItem = SheetID(id)
            } label: { Label(L("meeting_add_item"), systemImage: "plus") }
        } header: { Text(L("meeting_section_\(section.rawValue)")) }
    }

    private func participants(_ title: String, _ list: Binding<[MeetingParticipant]>, key: String) -> some View {
        Section(title) {
            ForEach(Array(list.wrappedValue.enumerated()), id: \.offset) { i, p in
                Label(p.name ?? "", systemImage: p.kind == .group ? "person.3" : "person")
                    .swipeActions { Button(L("common_delete"), role: .destructive) { list.wrappedValue.remove(at: i) } }
            }
            if typingFor == key {
                TextFieldInline(placeholder: L("meeting_person_name")) { name in
                    list.wrappedValue.append(MeetingParticipant(kind: .group, name: name))
                    typingFor = nil
                }
            }
            Button { addingTo = SheetID(key) } label: { Label(L("meeting_add_person"), systemImage: "plus") }
        }
    }

    private func itemSheet(_ id: String) -> some View {
        MeetingItemSheet(item: row(id)) { editing.draft.items.removeAll { $0.id == id } }
            .onDisappear { editing.draft.items.removeAll { $0.id == id && $0.isBlankRow } }
    }

    private func export(pdf: Bool) {
        Task { await app.run {
            let id = try await synced()
            let data = pdf ? try await app.api.exportMeetingPdf(meetingId: id) : try await app.api.exportMeeting(meetingId: id)
            share = SharedFile(url: try app.exportFile(data, name: "\(title.isEmpty ? L("file_meeting") : title).\(pdf ? "pdf" : "xlsx")"))
        } }
    }
}

private struct MeetingItemRow: View {
    let item: MeetingItem
    let onToggle: () -> Void
    let onEdit: () -> Void
    var body: some View {
        HStack(alignment: .top) {
            Button(action: onToggle) {
                Image(systemName: item.status == .done ? "checkmark.square.fill" : "square").foregroundStyle(K.accent)
            }
            .buttonStyle(.borderless)
            Button(action: onEdit) {
                VStack(alignment: .leading, spacing: 2) {
                    Text((item.content ?? "").isEmpty ? "—" : item.content ?? "").foregroundStyle(K.ink)
                    HStack(spacing: 6) {
                        if let m = item.module, !m.isEmpty { Mono(m) }
                        if item.priority == true { Pill(text: L("meeting_item_priority"), hue: K.rose) }
                        ForEach(item.tasks ?? [], id: \.id) { Mono($0.code ?? "", color: K.accentInk) }
                    }
                    if let n = item.note, !n.isEmpty { Text(n).font(.caption).foregroundStyle(K.inkMuted) }
                }
            }
            .buttonStyle(.plain)
        }
    }
}

/// Text field with an Add button, inline in a form.
private struct TextFieldInline: View {
    let placeholder: String
    let onSubmit: (String) -> Void
    @State private var text = ""
    var body: some View {
        HStack {
            TextField(placeholder, text: $text).onSubmit { if !text.isEmpty { onSubmit(text) } }
            Button(L("common_add")) { onSubmit(text) }.disabled(text.isEmpty)
        }
    }
}

/// Edits a row in place: every keystroke goes into the minutes, so swiping the sheet away loses nothing.
private struct MeetingItemSheet: View {
    @Binding var item: MeetingItem
    let onDelete: () -> Void
    @Environment(\.dismiss) private var dismiss

    private func text(_ k: WritableKeyPath<MeetingItem, String?>) -> Binding<String> {
        Binding(get: { item[keyPath: k] ?? "" }, set: { item[keyPath: k] = $0 })
    }

    var body: some View {
        KNavStack {
            Form {
                KMultiField(L("common_content"), text: text(\.content), lines: 2...8)
                TextField(L("meeting_item_module"), text: text(\.module))
                KMultiField(L("common_note"), text: text(\.note))
                Toggle(L("meeting_item_priority"), isOn: Binding(get: { item.priority == true }, set: { item.priority = $0 }))
                Button(L("common_delete"), role: .destructive) { onDelete(); dismiss() }
            }
            .navigationTitle(L("meeting_items")).navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button(L("common_done")) { dismiss() } } }
        }
    }
}
