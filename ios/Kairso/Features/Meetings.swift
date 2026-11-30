import SwiftUI

struct MeetingsView: View {
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @Environment(Router.self) private var router
    @State private var search = ""
    @State private var list = Paged<MeetingMinutesResponse>()
    @State private var projects = Query<[String: String]>()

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
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @Environment(Router.self) private var router
    @State private var meeting = Query<MeetingMinutesResponse?>()
    @State private var projects = Query<[ProjectResponse]>()
    @State private var members = Query<[WorkspaceMemberResponse]>()
    @State private var title = ""
    @State private var date = Date()
    @State private var location = ""
    @State private var summary = ""
    @State private var projectId = ""
    @State private var attendees: [MeetingParticipant] = []
    @State private var recorders: [MeetingParticipant] = []
    @State private var items: [MeetingItem] = []
    @State private var loaded = false
    @State private var editingItem: SheetID?
    @State private var addingTo: SheetID?
    @State private var typingFor: String?
    @State private var share: SharedFile?
    @State private var confirmDelete = false
    @State private var busy = false

    private var isNew: Bool { meetingId == "new" }

    var body: some View {
        Form {
            if !loaded { LoadingView() } else {
                Section {
                    TextField(L("common_title"), text: $title)
                    DatePicker(L("meeting_date"), selection: $date, displayedComponents: .date)
                    TextField(L("meeting_location"), text: $location)
                    Picker(L("meeting_project"), selection: $projectId) {
                        Text(L("common_none")).tag("")
                        ForEach(projects.data ?? [], id: \.id) { Text($0.name ?? "").tag($0.id ?? "") }
                    }
                    .disabled(!isNew)
                }
                participants(L("meeting_attendees"), $attendees, key: "attendees")
                participants(L("meeting_recorders"), $recorders, key: "recorders")
                Section(L("meeting_summary")) { TextField(L("meeting_summary"), text: $summary, axis: .vertical).lineLimit(3...10) }
                ForEach([MeetingSection.deployed, .planned, .backlog], id: \.self) { section in
                    itemsSection(section)
                }
                if let sigs = meeting.data??.signatures, !sigs.isEmpty {
                    Section(L("meeting_signatures")) {
                        ForEach(sigs, id: \.role) { s in LabeledContent(s.name ?? "", value: signatureText(s)) }
                    }
                }
            }
        }
        .navigationTitle(isNew ? L("meetings_new") : (title.isEmpty ? L("meetings_title") : title))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button(L(isNew ? "common_create" : "common_save")) { save() }.disabled(title.isEmpty || !loaded || busy)
            }
            if !isNew {
                ToolbarItem(placement: .primaryAction) {
                    Menu {
                        Button(L("common_export_pdf")) { export(pdf: true) }
                        Button(L("common_export_excel")) { export(pdf: false) }
                        ForEach([("preparer", "sign_preparer"), ("controller", "sign_controller")], id: \.0) { role, label in
                            let signed = (meeting.data??.signatures ?? []).contains { $0.role == role && $0.userId == ws.me?.id }
                            Button(L(signed ? "sign_remove" : label)) {
                                Task { await app.run {
                                    meeting.data = signed ? try await app.api.unsignMeeting(meetingId: meetingId, role: role) : try await app.api.signMeeting(meetingId: meetingId, role: role)
                                } }
                            }
                        }
                        Button(L("common_delete"), role: .destructive) { confirmDelete = true }
                    } label: { Image(systemName: "ellipsis.circle") }
                }
            }
        }
        .query(meeting, id: meetingId, topics: [.meetings]) { isNew ? nil : try await app.api.getMeeting(meetingId: meetingId) }
        .query(projects, id: ws.id) { try await app.api.allProjects(ws.id) }
        .query(members, id: ws.id) { try await app.api.allMembers(ws.id) }
        .onChange(of: (meeting.data ?? nil)?.id) { _, _ in fill() }
        .onAppear { if isNew { loaded = true } else { fill() } }
        .sheet(item: $share) { ShareSheet(items: [$0.url]) }
        .sheet(item: $editingItem) { s in itemSheet(Int(s.id) ?? 0) }
        .sheet(item: $addingTo) { s in
            PickerSheet(title: L("meeting_add_person"), options: personOptions()) { id in addPerson(id, to: s.id) }
        }
        .confirmationDialog(L("common_confirm_delete"), isPresented: $confirmDelete, titleVisibility: .visible) {
            Button(L("common_delete"), role: .destructive) {
                Task { await app.run { try await app.api.deleteMeeting(meetingId: meetingId); app.realtime.invalidate(.meetings); router.back() } }
            }
        }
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
        if key == "attendees" { attendees.append(p) } else { recorders.append(p) }
    }

    private func indexes(in section: MeetingSection) -> [Int] {
        items.indices.filter { (items[$0].section ?? .planned) == section }
    }

    private func itemsSection(_ section: MeetingSection) -> some View {
        Section {
            ForEach(indexes(in: section), id: \.self) { i in
                MeetingItemRow(item: items[i], onToggle: { items[i].status = items[i].status == .done ? .open : .done }, onEdit: { editingItem = SheetID("\(i)") })
                    .swipeActions { Button(L("common_delete"), role: .destructive) { items.remove(at: i) } }
            }
            Button {
                items.append(MeetingItem(section: section, status: .open))
                editingItem = SheetID("\(items.count - 1)")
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

    private func itemSheet(_ i: Int) -> some View {
        let it = items.indices.contains(i) ? items[i] : MeetingItem()
        return MeetingItemSheet(item: it) { updated in
            if let updated { if items.indices.contains(i) { items[i] = updated } }
            else if items.indices.contains(i) { items.remove(at: i) }
        }
    }

    private func fill() {
        guard let m = meeting.data ?? nil, !loaded || !isNew else { return }
        title = m.title ?? ""; date = parseDate(m.meetingDate) ?? Date(); location = m.location ?? ""; summary = m.summary ?? ""
        projectId = m.projectId ?? ""; attendees = m.attendees ?? []; recorders = m.recorders ?? []; items = m.items ?? []
        loaded = true
    }

    private func save() {
        busy = true
        Task {
            await app.run(success: L("common_saved")) {
                if isNew {
                    let created = try await app.api.createMeeting(workspaceId: ws.id, body: CreateMeetingMinutesRequest(
                        attendees: attendees, items: items, location: location.isEmpty ? nil : location, meetingDate: dayKey(date),
                        projectId: projectId.isEmpty ? nil : projectId, recorders: recorders, summary: summary.isEmpty ? nil : summary, title: title))
                    app.realtime.invalidate(.meetings)
                    router.back()
                    router.go(.meeting(created.id ?? ""))
                } else {
                    meeting.data = try await app.api.updateMeeting(meetingId: meetingId, body: UpdateMeetingMinutesRequest(
                        attendees: attendees, items: items, location: location, meetingDate: dayKey(date), recorders: recorders, summary: summary, title: title))
                }
            }
            busy = false
        }
    }

    private func export(pdf: Bool) {
        Task { await app.run {
            let data = pdf ? try await app.api.exportMeetingPdf(meetingId: meetingId) : try await app.api.exportMeeting(meetingId: meetingId)
            share = SharedFile(url: try app.exportFile(data, name: "\(title.isEmpty ? "meeting" : title).\(pdf ? "pdf" : "xlsx")"))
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

private struct MeetingItemSheet: View {
    let item: MeetingItem
    /// nil removes the item.
    let onDone: (MeetingItem?) -> Void
    @State private var content = ""
    @State private var module = ""
    @State private var note = ""
    @State private var priority = false
    @Environment(\.dismiss) private var dismiss
    var body: some View {
        NavigationStack {
            Form {
                TextField(L("common_content"), text: $content, axis: .vertical).lineLimit(2...8)
                TextField(L("meeting_item_module"), text: $module)
                TextField(L("common_note"), text: $note, axis: .vertical)
                Toggle(L("meeting_item_priority"), isOn: $priority)
                Button(L("common_delete"), role: .destructive) { onDone(nil); dismiss() }
            }
            .navigationTitle(L("meeting_items")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { if (item.content ?? "").isEmpty { onDone(nil) }; dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_save")) {
                        var it = item
                        it.content = content; it.module = module.isEmpty ? nil : module; it.note = note.isEmpty ? nil : note; it.priority = priority
                        onDone(it); dismiss()
                    }
                    .disabled(content.trimmingCharacters(in: .whitespaces).isEmpty)
                }
            }
            .onAppear { content = item.content ?? ""; module = item.module ?? ""; note = item.note ?? ""; priority = item.priority == true }
        }
    }
}
