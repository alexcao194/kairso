import SwiftUI

struct PerformanceView: View {
    @State var initialTab: String
    var body: some View {
        VStack(spacing: 0) {
            Picker("", selection: $initialTab) {
                Text(L("perf_tab_initiatives")).tag("initiatives")
                Text(L("perf_tab_feedbacks")).tag("feedbacks")
                Text(L("perf_tab_late")).tag("late")
            }
            .pickerStyle(.segmented).padding(12)
            Group {
                switch initialTab {
                case "feedbacks": CustomerFeedbackTab()
                case "late": LateTab()
                default: InitiativesTab()
                }
            }
            .frame(maxHeight: .infinity)
        }
        .background(K.bg)
        .navigationTitle(L("perf_title"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

extension InitiativeResponse: Identifiable {}

private struct InitiativesTab: View {
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @State private var status: String?
    @State private var list = Paged<InitiativeResponse>()
    @State private var open: InitiativeResponse?
    @State private var creating = false

    var body: some View {
        List {
            ChipRow(options: [String?.none] + InitiativeStatus.allCases.map { Optional($0.rawValue) }, selected: $status) {
                $0 == nil ? L("common_all") : initiativeStatusLabel(InitiativeStatus(rawValue: $0!))
            }
            .listRowInsets(EdgeInsets()).listRowBackground(Color.clear)
            if list.items.isEmpty, !list.loading { EmptyStateView(text: L("perf_empty_initiatives"), systemImage: "lightbulb") }
            ForEach(list.items) { i in
                Button { open = i } label: {
                    HStack(alignment: .top, spacing: 10) {
                        AvatarView(name: i.proposer?.name, url: i.proposer?.avatar, size: 32)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(i.content ?? "").foregroundStyle(K.ink).lineLimit(3)
                            Text([i.proposer?.name, i.estimate.map { hoursShort($0) }, fmtDate(i.createdAt)].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                        }
                        Spacer()
                        Pill(text: initiativeStatusLabel(i.status), hue: K.initiative(i.status))
                    }
                }
                .buttonStyle(.plain)
            }
            if list.hasMore { Button(L("common_load_more")) { Task { await list.loadMore() } } }
        }
        .listStyle(.plain)
        .toolbar { ToolbarItem(placement: .primaryAction) { Button { creating = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("perf_new_initiative")) } }
        .refreshable { await list.reload() }
        .paged(list, id: "\(ws.id)-\(status ?? "")", topics: [.performance]) { page in
            let r = try await app.api.listInitiatives(workspaceId: ws.id, status: status, limit: 30, page: page)
            return (r.items ?? [], r.hasMore ?? false)
        }
        .sheet(isPresented: $creating) { InitiativeSheet(initiative: nil) { Task { await list.reload() } } }
        .sheet(item: $open) { InitiativeSheet(initiative: $0) { Task { await list.reload() } } }
    }
}

private struct InitiativeSheet: View {
    let initiative: InitiativeResponse?
    let onChanged: () -> Void
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @Environment(\.dismiss) private var dismiss
    @State private var content = ""
    @State private var estimate = ""
    @State private var changes = ""
    @State private var ref: (String, String)?
    @State private var picking = false
    @State private var hasEarliest = false
    @State private var earliest = Date()
    @State private var status: InitiativeStatus = .proposed
    @State private var confirmDelete = false

    var body: some View {
        let canManage = ws.isAdmin || ws.can("performance.manage")
        NavigationStack {
            Form {
                TextField(L("common_content"), text: $content, axis: .vertical).lineLimit(3...10)
                TextField(L("perf_estimate"), text: $estimate).keyboardType(.decimalPad)
                if initiative == nil {
                    Button { picking = true } label: { LabeledContent(L("perf_ref_member"), value: ref?.1 ?? "—") }
                    Toggle(L("perf_earliest_approval"), isOn: $hasEarliest)
                    if hasEarliest { DatePicker(L("perf_earliest_approval"), selection: $earliest, displayedComponents: .date) }
                } else {
                    LabeledContent(L("perf_ref_member"), value: initiative?.refMember?.name ?? "—")
                    TextField(L("perf_changes_after"), text: $changes, axis: .vertical)
                    if canManage {
                        Picker(L("common_status"), selection: $status) { ForEach(InitiativeStatus.allCases, id: \.self) { Text(initiativeStatusLabel($0)).tag($0) } }
                    }
                    Button(L("common_delete"), role: .destructive) { confirmDelete = true }
                }
            }
            .navigationTitle(L(initiative == nil ? "perf_new_initiative" : "common_edit")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) { Button(L("common_save")) { save(canManage) }.disabled(content.isEmpty) }
            }
            .onAppear {
                content = initiative?.content ?? ""; estimate = initiative?.estimate.map { fmtHours($0) } ?? ""
                changes = initiative?.changesAfter ?? ""; status = initiative?.status ?? .proposed
            }
            .sheet(isPresented: $picking) { MemberPicker(title: L("perf_ref_member")) { ref = ($0, $1) } }
            .confirmationDialog(L("common_confirm_delete"), isPresented: $confirmDelete, titleVisibility: .visible) {
                Button(L("common_delete"), role: .destructive) {
                    Task { if await app.run({ try await app.api.deleteInitiative(initiativeId: initiative?.id ?? ""); onChanged() }) { dismiss() } }
                }
            }
        }
    }

    private func save(_ canManage: Bool) {
        Task {
            let ok = await app.run {
                if let i = initiative {
                    _ = try await app.api.updateInitiative(initiativeId: i.id ?? "", body: UpdateInitiativeRequest(
                        changesAfter: changes, content: content, estimate: parseDecimal(estimate), status: canManage && status != i.status ? status : nil))
                } else {
                    _ = try await app.api.createInitiative(workspaceId: ws.id, body: CreateInitiativeRequest(
                        content: content, earliestApprovalDate: hasEarliest ? dayKey(earliest) : nil, estimate: parseDecimal(estimate), refMemberId: ref?.0))
                }
                onChanged()
            }
            if ok { dismiss() }
        }
    }
}

private struct CustomerFeedbackTab: View {
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @State private var list = Paged<FeedbackResponse>()
    @State private var creating = false

    var body: some View {
        let canManage = ws.isAdmin || ws.can("performance.manage")
        List {
            if list.items.isEmpty, !list.loading { EmptyStateView(text: L("perf_empty_feedbacks")) }
            ForEach(list.items, id: \.id) { f in
                VStack(alignment: .leading, spacing: 2) {
                    Text(f.content ?? "").lineLimit(3)
                    Text([f.feedbackText.map { "“\($0)”" }, (f.beneficiaries ?? []).compactMap(\.name).joined(separator: ", "), f.estimate.map { hoursShort($0) }, fmtDate(f.createdAt)]
                        .compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                }
                .swipeActions {
                    if canManage { Button(L("common_delete"), role: .destructive) { Task { await app.run { try await app.api.deleteCustomerFeedback(feedbackId: f.id ?? ""); await list.reload() } } } }
                }
            }
            if list.hasMore { Button(L("common_load_more")) { Task { await list.loadMore() } } }
        }
        .listStyle(.plain)
        .toolbar { if canManage { ToolbarItem(placement: .primaryAction) { Button { creating = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("perf_new_feedback")) } } }
        .refreshable { await list.reload() }
        .paged(list, id: ws.id, topics: [.performance]) { page in
            let r = try await app.api.listCustomerFeedbacks(workspaceId: ws.id, limit: 30, page: page)
            return (r.items ?? [], r.hasMore ?? false)
        }
        .sheet(isPresented: $creating) { CustomerFeedbackSheet { Task { await list.reload() } } }
    }
}

private struct CustomerFeedbackSheet: View {
    let onDone: () -> Void
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @Environment(\.dismiss) private var dismiss
    @State private var members = Query<[WorkspaceMemberResponse]>()
    @State private var content = ""
    @State private var text = ""
    @State private var estimate = ""
    @State private var chosen: Set<String> = []
    @State private var picking = false
    var body: some View {
        NavigationStack {
            Form {
                TextField(L("common_content"), text: $content, axis: .vertical).lineLimit(3...8)
                TextField(L("perf_feedback_text"), text: $text, axis: .vertical)
                TextField(L("perf_estimate"), text: $estimate).keyboardType(.decimalPad)
                Button { picking = true } label: {
                    LabeledContent(L("perf_beneficiaries"), value: (members.data ?? []).filter { chosen.contains($0.userId ?? "") }.compactMap(\.userName).joined(separator: ", "))
                }
            }
            .navigationTitle(L("perf_new_feedback")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_save")) {
                        Task {
                            let ok = await app.run {
                                _ = try await app.api.createCustomerFeedback(workspaceId: ws.id, body: CreateFeedbackRequest(
                                    beneficiaries: chosen.map { BeneficiaryRequest(userId: $0, weight: 1) }, content: content, estimate: parseDecimal(estimate), feedbackText: text.isEmpty ? nil : text))
                                onDone()
                            }
                            if ok { dismiss() }
                        }
                    }
                    .disabled(content.isEmpty)
                }
            }
            .query(members, id: ws.id) { try await app.api.allMembers(ws.id) }
            .sheet(isPresented: $picking) {
                MultiPickerSheet(title: L("perf_beneficiaries"), options: (members.data ?? []).map { Option(value: $0.userId ?? "", label: $0.userName ?? "", avatar: ($0.userName, $0.userAvatar)) },
                                 onDone: { chosen = $0 }, chosen: chosen)
            }
        }
    }
}
