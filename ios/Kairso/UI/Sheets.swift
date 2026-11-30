import SwiftUI

/// One text field in a [FormSheet].
struct FieldSpec: Identifiable {
    let id: String
    let label: String
    var initial = ""
    var multiline = false
    var keyboard: UIKeyboardType = .default
    var required = false
    var hint: String?
}

/// A sheet with text fields (plus optional extra controls); returns values by id.
struct FormSheet<Extra: View>: View {
    let title: String
    let fields: [FieldSpec]
    var confirm = L("common_save")
    @ViewBuilder var extra: () -> Extra
    let onSave: ([String: String]) -> Void
    @State private var values: [String: String] = [:]
    @Environment(\.dismiss) private var dismiss

    init(title: String, fields: [FieldSpec], confirm: String = L("common_save"), @ViewBuilder extra: @escaping () -> Extra, onSave: @escaping ([String: String]) -> Void) {
        self.title = title
        self.fields = fields
        self.confirm = confirm
        self.extra = extra
        self.onSave = onSave
        _values = State(initialValue: Dictionary(uniqueKeysWithValues: fields.map { ($0.id, $0.initial) }))
    }

    private func binding(_ id: String) -> Binding<String> {
        Binding(get: { values[id] ?? "" }, set: { values[id] = $0 })
    }

    private var valid: Bool { fields.allSatisfy { !$0.required || !(values[$0.id] ?? "").trimmingCharacters(in: .whitespaces).isEmpty } }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    ForEach(fields) { f in
                        VStack(alignment: .leading, spacing: 2) {
                            if f.multiline {
                                TextField(f.label, text: binding(f.id), axis: .vertical).lineLimit(3...10)
                            } else {
                                TextField(f.label, text: binding(f.id)).keyboardType(f.keyboard)
                                    .textInputAutocapitalization(f.keyboard == .default ? .sentences : .never)
                            }
                            if let hint = f.hint { Text(hint).font(.caption).foregroundStyle(K.inkFaint) }
                        }
                    }
                }
                extra()
            }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(confirm) {
                        onSave(values.mapValues { $0.trimmingCharacters(in: .whitespacesAndNewlines) })
                        dismiss()
                    }
                    .disabled(!valid)
                }
            }
        }
        .presentationDetents([.medium, .large])
    }
}

extension FormSheet where Extra == EmptyView {
    init(title: String, fields: [FieldSpec], confirm: String = L("common_save"), onSave: @escaping ([String: String]) -> Void) {
        self.init(title: title, fields: fields, confirm: confirm, extra: { EmptyView() }, onSave: onSave)
    }
}

struct Option<T: Hashable>: Identifiable {
    var id: T { value }
    let value: T
    let label: String
    var subtitle: String?
    var avatar: (String?, String?)?
    var systemImage: String?
}

/// Sheet that picks one value.
struct PickerSheet<T: Hashable>: View {
    let title: String
    let options: [Option<T>]
    var selected: T?
    let onSelect: (T) -> Void
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            List(options) { o in
                Button {
                    onSelect(o.value)
                    dismiss()
                } label: {
                    OptionRow(option: o, checked: o.value == selected)
                }
                .buttonStyle(.plain)
            }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } } }
        }
        .presentationDetents([.medium, .large])
    }
}

/// Sheet that toggles several values and confirms with Done.
struct MultiPickerSheet<T: Hashable>: View {
    let title: String
    let options: [Option<T>]
    let onDone: (Set<T>) -> Void
    @State var chosen: Set<T>
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            List(options) { o in
                Button {
                    if chosen.contains(o.value) { chosen.remove(o.value) } else { chosen.insert(o.value) }
                } label: {
                    OptionRow(option: o, checked: chosen.contains(o.value))
                }
                .buttonStyle(.plain)
            }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) { Button(L("common_done")) { onDone(chosen); dismiss() } }
            }
        }
        .presentationDetents([.medium, .large])
    }
}

private struct OptionRow<T: Hashable>: View {
    let option: Option<T>
    let checked: Bool
    var body: some View {
        HStack(spacing: 12) {
            if let a = option.avatar { AvatarView(name: a.0, url: a.1, size: 30) }
            if let img = option.systemImage { Image(systemName: img).foregroundStyle(K.accent) }
            VStack(alignment: .leading) {
                Text(option.label).foregroundStyle(K.ink)
                if let s = option.subtitle { Text(s).font(.caption).foregroundStyle(K.inkFaint) }
            }
            Spacer()
            if checked { Image(systemName: "checkmark").foregroundStyle(K.accent) }
        }
        .contentShape(Rectangle())
        .frame(minHeight: 40)
    }
}

/// Workspace members, for assigning people.
struct MemberPicker: View {
    let title: String
    var exclude: Set<String> = []
    let onPick: (String, String) -> Void
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @State private var members = Query<[WorkspaceMemberResponse]>()

    var body: some View {
        Group {
            if let list = members.data {
                PickerSheet(
                    title: title,
                    options: list.filter { $0.status?.rawValue != "pending" && !exclude.contains($0.userId ?? "") }
                        .map { Option(value: $0.userId ?? "", label: $0.userName ?? $0.userAlias ?? "", subtitle: $0.userAlias.map { "@\($0)" }, avatar: ($0.userName, $0.userAvatar)) }
                ) { id in onPick(id, list.first { $0.userId == id }?.userName ?? "") }
            } else {
                LoadingView()
            }
        }
        .query(members, id: ws.id, topics: [.members]) { try await app.api.allMembers(ws.id) }
    }
}

/// Wrapper so a String can drive `.sheet(item:)`.
struct SheetID: Identifiable, Hashable {
    let id: String
    init(_ id: String) { self.id = id }
}
