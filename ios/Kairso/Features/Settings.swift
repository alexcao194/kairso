import PhotosUI
import SwiftUI
import UserNotifications

private struct SectionItem: Identifiable {
    var id: String { key }
    let key: String, labelKey: String, icon: String, hue: Hue
    var adminOnly = false
}

private let groups: [(String, [SectionItem])] = [
    ("settings_group_you", [
        SectionItem(key: "profile", labelKey: "settings_profile", icon: "person", hue: K.blue),
        SectionItem(key: "appearance", labelKey: "settings_appearance", icon: "paintpalette", hue: K.violet),
        SectionItem(key: "notifications", labelKey: "settings_notifications", icon: "bell", hue: K.rose),
        SectionItem(key: "api-keys", labelKey: "settings_api_keys", icon: "key", hue: K.amber),
    ]),
    ("settings_group_workspace", [
        SectionItem(key: "workspace", labelKey: "settings_workspace_general", icon: "slider.horizontal.3", hue: K.blue, adminOnly: true),
        SectionItem(key: "members", labelKey: "settings_members", icon: "person.3", hue: K.green),
        SectionItem(key: "permissions", labelKey: "settings_permissions", icon: "lock.shield", hue: K.violet, adminOnly: true),
        SectionItem(key: "resources", labelKey: "nav_resources", icon: "tray.full", hue: K.cyan),
        SectionItem(key: "labels", labelKey: "settings_labels", icon: "tag", hue: K.pink),
    ]),
    ("settings_group_operations", [
        SectionItem(key: "attendance", labelKey: "settings_attendance", icon: "calendar", hue: K.teal, adminOnly: true),
        SectionItem(key: "kpi", labelKey: "settings_kpi", icon: "speedometer", hue: K.orange, adminOnly: true),
        SectionItem(key: "files", labelKey: "settings_files", icon: "folder", hue: K.cyan, adminOnly: true),
        SectionItem(key: "quotes", labelKey: "settings_quotes", icon: "doc.plaintext", hue: K.green, adminOnly: true),
    ]),
    ("settings_group_system", [
        SectionItem(key: "webhooks", labelKey: "settings_webhooks", icon: "point.3.connected.trianglepath.dotted", hue: K.violet, adminOnly: true),
        SectionItem(key: "audit", labelKey: "settings_audit", icon: "clock.arrow.circlepath", hue: K.blue),
        SectionItem(key: "about", labelKey: "settings_about", icon: "info.circle", hue: K.teal),
    ]),
]

struct SettingsView: View {
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router

    var body: some View {
        List {
            Section {
                Button { router.go(.profile(nil)) } label: {
                    HStack(spacing: 12) {
                        AvatarView(name: ws.me?.name, url: ws.me?.avatar, size: 44)
                        VStack(alignment: .leading) { Text(ws.me?.name ?? "").font(.headline).foregroundStyle(K.ink); Text(ws.me?.email ?? "").font(.caption).foregroundStyle(K.inkFaint) }
                    }
                }
            }
            ForEach(groups, id: \.0) { title, items in
                let visible = items.filter { (!$0.adminOnly || ws.isAdmin) && ($0.key != "kpi" || ws.kpiOn) }
                if !visible.isEmpty {
                    Section(L(title)) {
                        ForEach(visible) { s in
                            Button { router.go(s.key == "profile" ? .profile(nil) : .settingsSection(s.key)) } label: {
                                HStack(spacing: 12) { IconTile(systemImage: s.icon, hue: s.hue); Text(L(s.labelKey)).foregroundStyle(K.ink) }
                            }
                        }
                    }
                }
            }
        }
        .navigationTitle(L("settings_title"))
    }
}

struct SettingsSectionView: View {
    let section: String
    var body: some View {
        Group {
            switch section {
            case "profile": ProfileSection()
            case "appearance": AppearanceSection()
            case "notifications": NotificationsSection()
            case "api-keys": APIKeysSection()
            case "workspace": WorkspaceSection()
            case "members": MembersSection()
            case "permissions": PermissionsSection()
            case "resources": WorkspaceResources()
            case "labels": LabelsSection()
            case "attendance": AttendanceSettingsSection()
            case "kpi": KPISettingsSection()
            case "files": FileSettingsSection()
            case "quotes": QuoteSettingsSection()
            case "webhooks": WebhooksSection()
            case "audit": AuditSection()
            default: AboutSection()
            }
        }
        .navigationTitle(L(section == "profile" ? "profile_info" : groups.flatMap(\.1).first { $0.key == section }?.labelKey ?? "settings_title"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

// MARK: You

private struct ProfileSection: View {
    @EnvironmentObject private var app: AppModel
    @StateObject private var me = Query<UserResponse>()
    @State private var f: [String: String] = [:]

    var body: some View {
        Form {
            if let u = me.data {
                Section {
                    HStack {
                        AvatarView(name: u.name, url: u.avatar, size: 64)
                        KPhotoPicker(L("profile_change_avatar")) { setAvatar($0) }
                    }
                    Text(u.email ?? "").foregroundStyle(K.inkFaint)
                }
                Section {
                    ForEach([("name", "profile_name"), ("alias", "profile_alias"), ("nickname", "profile_nickname"), ("phone", "profile_phone"), ("birthday", "profile_birthday"), ("bio", "profile_bio")], id: \.0) { k, label in
                        field(L(label) + (k == "birthday" ? " (YYYY-MM-DD)" : ""), Binding(get: { f[k] ?? "" }, set: { f[k] = $0 }), multiline: k == "bio")
                    }
                }
                Button(L("common_save")) {
                    Task { await app.run(success: L("common_saved")) {
                        me.data = try await app.api.updateCurrentUser(body: UpdateMeRequest(alias: f["alias"], bio: f["bio"], birthday: (f["birthday"] ?? "").isEmpty ? nil : f["birthday"],
                                                                                            name: f["name"], nickname: f["nickname"], phone: f["phone"]))
                        app.realtime.invalidate(.me)
                    } }
                }
                PasswordFormSection()
            } else { LoadingView() }
        }
        .query(me, topics: [.me]) { try await app.api.getCurrentUser() }
        .onValueChange(of: me.data?.id) { _ in
            guard let u = me.data else { return }
            f = ["name": u.name ?? "", "alias": u.alias ?? "", "nickname": u.nickname ?? "", "phone": u.phone ?? "", "birthday": String((u.birthday ?? "").prefix(10)), "bio": u.bio ?? ""]
        }
    }

    private func setAvatar(_ data: Data) {
        Task { await app.run {
                let up = try await app.upload(PickedFile(name: "avatar.jpg", contentType: "image/jpeg", data: data), kind: "user")
                me.data = try await app.api.updateCurrentUser(body: UpdateMeRequest(avatar: up.fileURL))
                app.realtime.invalidate(.me)
        } }
    }
}

/// Change the Kairso password, or add one to an account that signs in with Google or Apple.
private struct PasswordFormSection: View {
    @EnvironmentObject private var app: AppModel
    @State private var account: AccountResponse?
    @State private var open = false
    @State private var busy = false
    @State private var current = ""
    @State private var next = ""
    @State private var again = ""
    @State private var error: String?

    var body: some View {
        Section {
            if let has = account?.hasPassword {
                if open {
                    if has { SecureField(L("password_current"), text: $current).textContentType(.password) }
                    SecureField(L("password_new"), text: $next).textContentType(.newPassword)
                    SecureField(L("login_confirm_password"), text: $again).textContentType(.newPassword)
                    Text(error ?? L("password_note")).font(.footnote).foregroundStyle(error == nil ? K.inkMuted : Color.red)
                    Button(L("common_save"), action: save).disabled(busy)
                    Button(L("common_cancel")) { close() }
                } else {
                    Button(L(has ? "password_change" : "password_add")) { open = true }
                }
            }
        }
        .task { account = try? await app.api.getSignInAccount() }
    }

    private func close() {
        open = false
        (current, next, again, error) = ("", "", "", nil)
    }

    private func save() {
        if next.count < 8 { error = L("login_pw_too_short"); return }
        if next != again { error = L("login_pw_mismatch"); return }
        error = nil
        busy = true
        Task {
            await app.run(success: L("password_saved")) {
                try await app.auth.changePassword(current: current, newPassword: next)
                close()
                account = try? await app.api.getSignInAccount()
            }
            busy = false
        }
    }
}

private struct AppearanceSection: View {
    @EnvironmentObject private var app: AppModel
    var body: some View {
        Form {
            Picker(L("settings_appearance"), selection: $app.themeMode) {
                Text(L("settings_theme_system")).tag("system")
                Text(L("settings_theme_light")).tag("light")
                Text(L("settings_theme_dark")).tag("dark")
            }
            .pickerStyle(.inline)
            Section(L("settings_language")) {
                Text(L("settings_language_hint")).foregroundStyle(K.inkMuted)
                Button(L("common_settings")) { if let u = URL(string: UIApplication.openSettingsURLString) { UIApplication.shared.open(u) } }
            }
        }
    }
}

private struct NotificationsSection: View {
    @State private var on = false
    var body: some View {
        Form {
            Text(L(on && AuthService.hasNativeConfig ? "settings_push_on" : "settings_push_off"))
            Button(L("common_settings")) { if let u = URL(string: UIApplication.openSettingsURLString) { UIApplication.shared.open(u) } }
        }
        .task { on = await UNUserNotificationCenter.current().notificationSettings().authorizationStatus == .authorized }
    }
}

extension APIKeyResponse: Identifiable {}

private struct APIKeysSection: View {
    @EnvironmentObject private var app: AppModel
    @StateObject private var keys = Query<[APIKeyResponse]>()
    @State private var creating = false
    @State private var created: String?
    @State private var revoking: APIKeyResponse?

    var body: some View {
        List {
            if let c = created {
                Section {
                    Text(c).font(.mono(13)).textSelection(.enabled)
                    Text(L("apikey_created")).font(.caption).foregroundStyle(K.amber.ink)
                    KShareLink(item: c) { Label(L("common_copy"), systemImage: "doc.on.doc") }
                }
            }
            if let list = keys.data {
                if list.isEmpty { Text(L("apikey_empty")).foregroundStyle(K.inkFaint) }
                ForEach(list) { k in
                    VStack(alignment: .leading) {
                        Text(k.name ?? "")
                        Text(["\(k.prefix ?? "")…", k.lastUsedAt.map { L("apikey_last_used", relativeTime($0)) } ?? L("apikey_never_used"), k.expiresAt.map { "→ " + fmtDate($0) }].compactMap { $0 }.joined(separator: " · "))
                            .font(.caption).foregroundStyle(K.inkFaint)
                    }
                    .swipeActions { Button(L("apikey_revoke"), role: .destructive) { revoking = k } }
                }
            } else { LoadingView() }
        }
        .toolbar { ToolbarItem(placement: .primaryAction) { Button { creating = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("apikey_new")) } }
        .query(keys) { try await app.api.listMyApiKeys() }
        .sheet(isPresented: $creating) {
            FormSheet(title: L("apikey_new"), fields: [FieldSpec(id: "name", label: L("common_name"), required: true), FieldSpec(id: "days", label: L("apikey_expires_days"), keyboard: .numberPad)]) { v in
                Task { await app.run { created = try await app.api.createApiKey(body: CreateAPIKeyRequest(expiresInDays: Int(v["days"] ?? ""), name: v["name"])).key; await keys.reload() } }
            }
        }
        .confirmationDialog(L("apikey_revoke_confirm"), isPresented: Binding(get: { revoking != nil }, set: { if !$0 { revoking = nil } }), titleVisibility: .visible) {
            Button(L("apikey_revoke"), role: .destructive) { if let k = revoking { Task { await app.run { try await app.api.revokeApiKey(keyId: k.id ?? ""); await keys.reload() } } } }
        }
    }
}

// MARK: Workspace

private let brandColors = ["#4F46E5", "#2563EB", "#7C3AED", "#DB2777", "#E11D48", "#EA580C", "#D97706", "#059669", "#0D9488", "#0891B2"]

private struct WorkspaceSection: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @State private var name = ""
    @State private var color: String?
    @State private var confirmDelete = false
    @State private var savingFeature = false

    var body: some View {
        Form {
            Section {
                HStack { AvatarView(name: ws.workspace?.name, url: ws.workspace?.avatar, size: 56, seed: ws.id); KPhotoPicker(L("profile_change_avatar")) { setAvatar($0) } }
                TextField(L("settings_workspace_name"), text: $name)
            }
            Section(L("settings_brand_color")) {
                LazyVGrid(columns: Array(repeating: GridItem(.flexible()), count: 5)) {
                    ForEach(brandColors, id: \.self) { c in
                        Circle().fill(Color(hexString: c) ?? .gray).frame(width: 32, height: 32)
                            .overlay(Circle().stroke(K.ink, lineWidth: color == c ? 2 : 0)).onTapGesture { color = c }
                    }
                }
            }
            Button(L("common_save")) {
                Task { await app.run(success: L("common_saved")) {
                    _ = try await app.api.updateWorkspace(workspaceId: ws.id, body: UpdateWorkspaceRequest(brandColor: color, name: name))
                    app.realtime.invalidate(.workspaces)
                } }
            }
            if ws.can("workspace.settings") {
                Section {
                    Toggle(L("settings_kpi"), isOn: Binding(get: { ws.kpiOn }, set: { setFeature(UpdateWorkspaceRequest(kpiEnabled: $0)) }))
                    Toggle(L("payroll_title"), isOn: Binding(get: { ws.payrollOn }, set: { setFeature(UpdateWorkspaceRequest(payrollEnabled: $0)) }))
                } header: { Text(L("settings_features")) } footer: { Text(L("settings_payroll_needs_kpi")) }
                    .disabled(savingFeature)
            }
            if ws.isHolder { Section { Button(L("settings_workspace_delete"), role: .destructive) { confirmDelete = true } } }
        }
        .onAppear { name = ws.workspace?.name ?? ""; color = ws.workspace?.brandColor }
        .confirmationDialog(L("settings_workspace_delete_confirm"), isPresented: $confirmDelete, titleVisibility: .visible) {
            Button(L("common_delete"), role: .destructive) { Task { await app.run { try await app.api.deleteWorkspace(workspaceId: ws.id); app.workspaceId = nil } } }
        }
    }

    private func setFeature(_ body: UpdateWorkspaceRequest) {
        savingFeature = true
        Task {
            await app.run(success: L("common_saved")) {
                // The answer has both switches: turning one can turn the other.
                ws.workspace = try await app.api.updateWorkspace(workspaceId: ws.id, body: body)
                app.realtime.invalidate(.workspaces)
            }
            savingFeature = false
        }
    }

    private func setAvatar(_ data: Data) {
        Task { await app.run {
            let up = try await app.upload(PickedFile(name: "workspace.jpg", contentType: "image/jpeg", data: data), kind: "workspace_file", owner: ws.id)
            _ = try await app.api.updateWorkspace(workspaceId: ws.id, body: UpdateWorkspaceRequest(avatar: up.fileURL))
            app.realtime.invalidate(.workspaces)
        } }
    }
}

extension WorkspaceMemberResponse: Identifiable { var id: String { userId ?? invitationId ?? "" } }

private struct MembersSection: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @StateObject private var members = Query<[WorkspaceMemberResponse]>()
    @StateObject private var customRoles = Query<[RoleResponse]>()
    @State private var inviting = false
    @State private var target: WorkspaceMemberResponse?
    @State private var removing: WorkspaceMemberResponse?
    @State private var assigning: WorkspaceMemberResponse?
    /// Picked in the action sheet; the confirmation opens once that sheet has finished closing —
    /// presenting it while the sheet was still dismissing was silently dropped.
    @State private var removeAfterSheet: WorkspaceMemberResponse?
    @State private var assignAfterSheet: WorkspaceMemberResponse?

    private var canManage: Bool { ws.isAdmin || ws.can("members.manage") }
    /// Built-in role and removal: not yourself, nobody above you.
    private func canEditBuiltin(_ m: WorkspaceMemberResponse) -> Bool {
        canManage && m.userId != ws.me?.id && roleRank(ws.role) >= roleRank(m.role?.rawValue)
    }
    /// Custom roles (as on the web): anyone but the holder, unless you are the holder; the server
    /// refuses roles with permissions you lack.
    private func canAssignCustom(_ m: WorkspaceMemberResponse) -> Bool {
        canManage && m.status?.rawValue != "pending" && !(m.userId ?? "").isEmpty && (m.role?.rawValue != "holder" || ws.isHolder) && !(customRoles.data ?? []).isEmpty
    }

    var body: some View {
        let held = rolesByMember(customRoles.data)
        List {
            if let list = members.data {
                ForEach(list) { m in
                    let pending = m.status?.rawValue == "pending"
                    let roles = held[m.userId ?? ""] ?? []
                    Button {
                        if canEditBuiltin(m) || canAssignCustom(m) { target = m } else if !pending, let uid = m.userId { router.go(.profile(uid)) }
                    } label: {
                        HStack(spacing: 10) {
                            AvatarView(name: m.userName, url: m.userAvatar, size: 36, profileId: pending ? nil : m.userId)
                            VStack(alignment: .leading, spacing: 3) {
                                Text(m.userName ?? m.userAlias ?? "").foregroundStyle(K.ink)
                                Text([m.userAlias.map { "@\($0)" }, pending ? L("settings_invite_pending") : nil].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                                if !roles.isEmpty { RoleChips(held: roles) }
                            }
                            Spacer()
                            Pill(text: roleLabel(m.role?.rawValue), hue: m.role?.rawValue == "holder" ? K.violet : m.role?.rawValue == "admin" ? K.blue : K.green)
                        }
                    }
                }
            } else { LoadingView() }
        }
        .toolbar { if canManage { ToolbarItem(placement: .primaryAction) { Button { inviting = true } label: { Image(systemName: "person.badge.plus") }.accessibilityLabel(L("settings_invite")) } } }
        .query(members, id: ws.id, topics: [.members]) { try await app.api.allMembers(ws.id) }
        .query(customRoles, id: ws.id, topics: [.roles, .members]) { try await app.api.listCustomRoles(workspaceId: ws.id) }
        .sheet(isPresented: $inviting) { InviteSheet { Task { await members.reload() } } }
        .sheet(item: $target, onDismiss: {
            if let m = removeAfterSheet { removeAfterSheet = nil; removing = m }
            if let m = assignAfterSheet { assignAfterSheet = nil; assigning = m }
        }) { m in
            let pending = m.status?.rawValue == "pending"
            let builtin = canEditBuiltin(m)
            let mine = (held[m.userId ?? ""] ?? []).compactMap(\.name).joined(separator: ", ")
            let options: [Option<String>] =
                (canAssignCustom(m) ? [Option(value: "custom", label: L("org_assign_roles"), subtitle: mine.isEmpty ? nil : mine)] : [])
                + (builtin && !pending ? ["member", "admin"].map { Option(value: "role:" + $0, label: roleLabel($0)) } : [])
                + (builtin ? [Option(value: "remove", label: L(pending ? "settings_cancel_invite" : "settings_remove_member"))] : [])
            PickerSheet(title: m.userName ?? "", options: options, selected: m.role.map { "role:" + $0.rawValue }) { r in
                switch r {
                case "custom": assignAfterSheet = m
                case "remove":
                    if pending { Task { await app.run { try await app.api.cancelWorkspaceInvitation(workspaceId: ws.id, invitationId: m.invitationId ?? ""); await members.reload() } } }
                    else { removeAfterSheet = m }
                default:
                    let role = String(r.dropFirst("role:".count))
                    Task { await app.run { _ = try await app.api.updateMemberRoleInWorkspace(workspaceId: ws.id, userId: m.userId ?? "", body: UpdateMemberRoleRequest(role: WorkspaceRole(rawValue: role))); await members.reload() } }
                }
            }
        }
        .sheet(item: $assigning) { m in
            let all = (customRoles.data ?? []).sorted { ($0.position ?? 0) < ($1.position ?? 0) }
            let before = Set((held[m.userId ?? ""] ?? []).compactMap(\.id))
            MultiPickerSheet(
                title: L("org_roles_of", m.userName ?? m.userAlias ?? ""),
                options: all.map { Option(value: $0.id ?? "", label: $0.name ?? "", subtitle: ($0.description ?? "").isEmpty ? nil : $0.description) },
                onDone: { chosen in
                    guard chosen != before else { return }
                    // Anti-escalation (403 ForbiddenRole): name the first changed role with a permission the caller lacks.
                    let changed = all.filter { r in chosen.symmetricDifference(before).contains(r.id ?? "") }
                    let culprit = ws.isHolder ? nil : changed.first { r in (r.permissions ?? []).contains { !ws.permissions.contains($0) } }
                    Task {
                        await app.run(success: L("org_roles_saved"), errorMessage: { e in
                            guard let e = e as? APIError, e.status == 403 else { return nil }
                            return culprit.map { L("org_role_forbidden", $0.name ?? "") } ?? e.message
                        }) {
                            _ = try await app.api.setAMembersCustomRoles(workspaceId: ws.id, userId: m.userId ?? "", body: SetMemberRolesRequest(roleIds: all.compactMap(\.id).filter { chosen.contains($0) }))
                            await customRoles.reload()
                            app.realtime.invalidate(.roles)
                        }
                    }
                },
                chosen: before
            )
        }
        .confirmationDialog(L("settings_remove_member_confirm", removing?.userName ?? ""), isPresented: Binding(get: { removing != nil }, set: { if !$0 { removing = nil } }), titleVisibility: .visible) {
            Button(L("settings_remove_member"), role: .destructive) {
                if let m = removing { Task { await app.run { try await app.api.removeMemberFromWorkspace(workspaceId: ws.id, userId: m.userId ?? ""); await members.reload() } } }
            }
        }
    }
}

private struct InviteSheet: View {
    let onDone: () -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @Environment(\.dismiss) private var dismiss
    @State private var alias = ""
    @State private var role = "member"
    var body: some View {
        KNavStack {
            Form {
                TextField(L("settings_invite_alias"), text: $alias).textInputAutocapitalization(.never).autocorrectionDisabled()
                Picker(L("common_role"), selection: $role) { Text(roleLabel("member")).tag("member"); Text(roleLabel("admin")).tag("admin") }
            }
            .navigationTitle(L("settings_invite")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_send")) {
                        Task {
                            let ok = await app.run {
                                _ = try await app.api.inviteMemberToWorkspace(workspaceId: ws.id, body: InviteMemberRequest(role: WorkspaceRole(rawValue: role), userAlias: alias.replacingOccurrences(of: "@", with: "")))
                                onDone()
                            }
                            if ok { dismiss() }
                        }
                    }
                    .disabled(alias.isEmpty)
                }
            }
        }
    }
}

private let permissionKeys: [(String, String)] = [
    ("workspace.settings", "perm_workspace_settings"), ("members.manage", "perm_members_manage"), ("attendance.manage", "perm_attendance_manage"),
    ("attendance.view_all", "perm_attendance_view_all"), ("quotes.manage", "perm_quotes_manage"), ("meetings.manage", "perm_meetings_manage"),
    ("files.manage", "perm_files_manage"), ("webhooks.manage", "perm_webhooks_manage"), ("performance.manage", "perm_performance_manage"), ("kpi.settings", "perm_kpi_settings"),
    ("org.manage", "perm_org_manage"), ("payroll.manage", "perm_payroll_manage"),
]

/// The role × permission matrix.
private struct PermissionsSection: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var perms = Query<RolePermissionsResponse>()
    @State private var matrix: [String: Set<String>] = [:]

    var body: some View {
        Form {
            ForEach(["admin", "member"], id: \.self) { role in
                Section(roleLabel(role)) {
                    ForEach(permissionKeys.filter { ws.permInUse($0.0) }, id: \.0) { key, label in
                        Toggle(L(label), isOn: Binding(get: { matrix[role]?.contains(key) == true }, set: { on in
                            if on { matrix[role, default: []].insert(key) } else { matrix[role]?.remove(key) }
                        }))
                    }
                }
            }
            Button(L("common_save")) {
                Task { await app.run(success: L("common_saved")) {
                    _ = try await app.api.updatePermissions(workspaceId: ws.id, body: UpdateRolePermissionsRequest(roles: matrix.mapValues { Array($0) }))
                    await perms.reload()
                } }
            }
            .disabled(!ws.isHolder)
        }
        .query(perms, id: ws.id) { try await app.api.getPermissions(workspaceId: ws.id) }
        .onValueChange(of: perms.data?.roles?.count) { _ in matrix = (perms.data?.roles ?? [:]).mapValues { Set($0) } }
    }
}

private struct WorkspaceResources: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    var body: some View {
        let api = app.api, w = ws.id
        ResourcesPane(key: "workspace:\(w)", source: ResourceSource(
            notes: { (try await api.listWorkspaceNotes(workspaceId: w, limit: 100).items ?? []).map { Resource(id: $0.id ?? "", title: $0.title ?? "", body: $0.content, url: nil, meta: "\($0.createdBy?.name ?? "") · \(fmtDate($0.updatedAt))") } },
            links: { (try await api.listWorkspaceLinks(workspaceId: w, limit: 100).items ?? []).map { Resource(id: $0.id ?? "", title: $0.title ?? "", body: nil, url: $0.url, meta: $0.createdBy?.name ?? "") } },
            files: { (try await api.listWorkspaceFiles(workspaceId: w, limit: 100).items ?? []).map { Resource(id: $0.id ?? "", title: $0.title ?? $0.fileName ?? "", body: nil, url: $0.fileUrl, meta: "\(formatBytes($0.sizeBytes)) · \(fmtDate($0.createdAt))") } },
            createNote: { t, c in _ = try await api.createWorkspaceNote(workspaceId: w, body: CreateWorkspaceNoteRequest(content: c, title: t)) },
            updateNote: { id, t, c in _ = try await api.updateWorkspaceNote(workspaceId: w, noteId: id, body: UpdateWorkspaceNoteRequest(content: c, title: t)) },
            deleteNote: { try await api.deleteWorkspaceNote(workspaceId: w, noteId: $0) },
            createLink: { t, u in _ = try await api.createWorkspaceLink(workspaceId: w, body: CreateWorkspaceLinkRequest(title: t, url: u)) },
            deleteLink: { try await api.deleteWorkspaceLink(workspaceId: w, linkId: $0) },
            uploadKind: "workspace_file", owner: w,
            createFile: { f in _ = try await api.createWorkspaceFile(workspaceId: w, body: CreateWorkspaceFileRequest(contentType: f.contentType, fileName: f.fileName, fileUrl: f.fileURL, sizeBytes: f.size, title: f.fileName)) },
            deleteFile: { try await api.deleteWorkspaceFile(workspaceId: w, fileId: $0) }
        ))
    }
}

private struct LabelsSection: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var labels = Query<[(String, [TaskLabelResponse])]>()
    var body: some View {
        List {
            if let groups = labels.data {
                if groups.isEmpty { Text(L("labels_empty")).foregroundStyle(K.inkFaint) }
                ForEach(groups, id: \.0) { project, rows in
                    Section(project) { ForEach(rows) { LabelChip(name: $0.name, color: $0.color) } }
                }
            } else { LoadingView() }
        }
        // The endpoint needs the project ids (as on the web); called without them it returned nothing.
        .query(labels, id: ws.id, topics: [.labels, .projects]) {
            let projects = try await app.api.allProjects(ws.id)
            if projects.isEmpty { return [] }
            let names = Dictionary(projects.compactMap { p in p.id.map { ($0, p.name ?? "") } }, uniquingKeysWith: { a, _ in a })
            let items = try await app.api.listTaskLabelsAcrossProjects(workspaceId: ws.id, projectIds: projects.compactMap(\.id).joined(separator: ",")).items ?? []
            let grouped = Dictionary(grouping: items) { names[$0.projectId ?? ""] ?? "" }
            return grouped.sorted { $0.key < $1.key }.map { ($0.key, $0.value) }
        }
    }
}

// MARK: Operations

private struct AttendanceSettingsSection: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var settings = Query<AttendanceSettingResponse>()
    @State private var validate = false
    @State private var f: [String: String] = [:]
    @State private var week = false

    var body: some View {
        Form {
            Toggle(L("cal_settings_validate"), isOn: $validate)
            ForEach([("lat", "cal_settings_lat"), ("lng", "cal_settings_lng"), ("radius", "cal_settings_radius"), ("ssid", "cal_settings_wifi"), ("bssid", "cal_settings_wifi")], id: \.0) { k, label in
                TextField(L(label) + (k == "bssid" ? " (BSSID)" : ""), text: Binding(get: { f[k] ?? "" }, set: { f[k] = $0 }))
                    .keyboardType(["lat", "lng", "radius"].contains(k) ? .decimalPad : .default)
            }
            Button(L("cal_settings_use_here")) {
                Task {
                    let b = await LocationProvider.shared.attendanceBody()
                    if let v = b.latitude { f["lat"] = String(v) }
                    if let v = b.longitude { f["lng"] = String(v) }
                    if let v = b.wifiSSID { f["ssid"] = v }
                    if let v = b.wifiBSSID { f["bssid"] = v }
                }
            }
            Button(L("common_save")) {
                Task { await app.run(success: L("common_saved")) {
                    _ = try await app.api.configureAttendanceSettings(workspaceId: ws.id, body: UpsertAttendanceSettingRequest(
                        allowedRadiusMeters: Int(f["radius"] ?? ""), companyLatitude: parseDecimal(f["lat"] ?? ""), companyLongitude: parseDecimal(f["lng"] ?? ""),
                        companyWifiBSSID: f["bssid"], companyWifiSSID: f["ssid"], validationEnabled: validate))
                    await settings.reload()
                } }
            }
            Section(L("settings_work_week")) { Button(L("cal_workspace_week")) { week = true } }
        }
        .query(settings, id: ws.id, topics: [.attendance]) { try await app.api.getAttendanceSettings(workspaceId: ws.id) }
        .onValueChange(of: settings.data?.updatedAt) { _ in
            guard let s = settings.data else { return }
            validate = s.validationEnabled == true
            f = ["lat": s.companyLatitude.map { String($0) } ?? "", "lng": s.companyLongitude.map { String($0) } ?? "", "radius": s.allowedRadiusMeters.map { String($0) } ?? "",
                 "ssid": s.companyWifiSSID ?? "", "bssid": s.companyWifiBSSID ?? ""]
        }
        .sheet(isPresented: $week) {
            WorkWeekEditor(title: L("cal_workspace_week"), load: { try await app.api.getWorkWeek(workspaceId: ws.id) }, save: { _ = try await app.api.setWorkWeek(workspaceId: ws.id, body: $0) })
        }
    }
}

private struct KPISettingsSection: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var s = Query<KPISettingsResponse>()
    @State private var f: [String: String] = [:]
    private let keys = [("progress", "kpi_progress"), ("quality", "kpi_quality"), ("punctuality", "kpi_punctuality"), ("initiative", "kpi_initiative"), ("customer", "kpi_customer"), ("attitude", "kpi_attitude")]

    var body: some View {
        let sum = keys.reduce(0.0) { $0 + (parseDecimal(f[$1.0] ?? "") ?? 0) }
        Form {
            Text(L("kpi_weights_hint") + " (\(fmtNumber(sum)))").foregroundStyle(sum == 100 ? K.inkMuted : K.danger)
            ForEach(keys, id: \.0) { k, label in
                KLabeled(L(label)) { TextField("0", text: Binding(get: { f[k] ?? "" }, set: { f[k] = $0 })).keyboardType(.decimalPad).multilineTextAlignment(.trailing) }
            }
            Button(L("common_save")) {
                func v(_ k: String) -> Double? { parseDecimal(f[k] ?? "") }
                Task { await app.run(success: L("common_saved")) {
                    _ = try await app.api.updateKpiSettings(workspaceId: ws.id, body: UpsertKPISettingsRequest(
                        attitudeWeight: v("attitude"), customerWeight: v("customer"), initiativeWeight: v("initiative"), progressWeight: v("progress"), punctualityWeight: v("punctuality"), qualityWeight: v("quality")))
                    await s.reload()
                } }
            }
        }
        .query(s, id: ws.id, topics: [.performance]) { try await app.api.getKpiSettings(workspaceId: ws.id) }
        .onValueChange(of: s.data?.updatedAt) { _ in
            guard let d = s.data else { return }
            f = ["progress": fmtNumber(d.progressWeight), "quality": fmtNumber(d.qualityWeight), "punctuality": fmtNumber(d.punctualityWeight),
                 "initiative": fmtNumber(d.initiativeWeight), "customer": fmtNumber(d.customerWeight), "attitude": fmtNumber(d.attitudeWeight)]
        }
    }
}

private struct FileSettingsSection: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var s = Query<FileSettingsResponse>()
    @State private var max = ""
    @State private var types = ""
    var body: some View {
        Form {
            TextField(L("files_max_size"), text: $max).keyboardType(.numberPad)
            Section { TextField(L("files_allowed_types"), text: $types) } footer: { Text(L("files_allowed_types_hint")) }
            Button(L("common_save")) {
                Task { await app.run(success: L("common_saved")) { _ = try await app.api.updateFileSettings(workspaceId: ws.id, body: UpsertFileSettingsRequest(allowedTypes: types, maxFileSizeMb: Int(max))) } }
            }
        }
        .query(s, id: ws.id) { try await app.api.getFileSettings(workspaceId: ws.id) }
        .onValueChange(of: s.data?.maxFileSizeMb) { _ in max = s.data?.maxFileSizeMb.map { String($0) } ?? ""; types = s.data?.allowedTypes ?? "" }
    }
}

private struct QuoteSettingsSection: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var s = Query<QuoteSettingsResponse>()
    @State private var f: [String: String] = [:]
    private let fields = [("companyName", "quote_settings_company"), ("taxCode", "quote_settings_tax_code"), ("address", "common_address"), ("phone", "common_phone"),
                          ("email", "common_email"), ("website", "quote_settings_website"), ("bankInfo", "quote_settings_bank"), ("numberPrefix", "quote_settings_prefix"),
                          ("defaultCurrency", "quote_currency"), ("defaultValidDays", "quote_settings_valid_days"), ("defaultVatRate", "quote_vat_rate"), ("defaultTerms", "quote_terms")]

    var body: some View {
        Form {
            ForEach(fields, id: \.0) { k, label in
                field(L(label), Binding(get: { f[k] ?? "" }, set: { f[k] = $0 }), multiline: ["bankInfo", "defaultTerms", "address"].contains(k))
            }
            Button(L("common_save")) {
                let cur = s.data
                Task { await app.run(success: L("common_saved")) {
                    _ = try await app.api.updateQuoteSettings(workspaceId: ws.id, body: QuoteSettingsRequest(
                        address: f["address"], bankInfo: f["bankInfo"], companyName: f["companyName"], defaultCurrency: (f["defaultCurrency"] ?? "").isEmpty ? nil : f["defaultCurrency"],
                        defaultTerms: f["defaultTerms"], defaultValidDays: Int(f["defaultValidDays"] ?? ""), defaultVatRate: parseDecimal(f["defaultVatRate"] ?? ""), email: f["email"],
                        logoUrl: cur?.logoUrl, numberPrefix: f["numberPrefix"], phone: f["phone"], signatureUrl: cur?.signatureUrl, taxCode: f["taxCode"], website: f["website"]))
                    await s.reload()
                } }
            }
        }
        .query(s, id: ws.id, topics: [.quotes]) { try await app.api.getQuoteSettings(workspaceId: ws.id) }
        .onValueChange(of: s.data?.companyName) { _ in
            guard let d = s.data else { return }
            f = ["companyName": d.companyName ?? "", "taxCode": d.taxCode ?? "", "address": d.address ?? "", "phone": d.phone ?? "", "email": d.email ?? "",
                 "website": d.website ?? "", "bankInfo": d.bankInfo ?? "", "numberPrefix": d.numberPrefix ?? "", "defaultCurrency": d.defaultCurrency ?? "",
                 "defaultValidDays": d.defaultValidDays.map { String($0) } ?? "", "defaultVatRate": d.defaultVatRate.map { fmtNumber($0) } ?? "", "defaultTerms": d.defaultTerms ?? ""]
        }
    }
}

// MARK: System

extension WebhookResponse: Identifiable {}

private struct WebhooksSection: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var hooks = Query<[WebhookResponse]>()
    @State private var editing: WebhookResponse?
    @State private var creating = false

    var body: some View {
        List {
            if let list = hooks.data {
                if list.isEmpty { Text(L("webhook_empty")).foregroundStyle(K.inkFaint) }
                ForEach(list) { h in
                    Button { editing = h } label: {
                        HStack {
                            VStack(alignment: .leading) {
                                Text(h.name ?? "").foregroundStyle(K.ink)
                                Text([h.url, h.lastStatus.map { "HTTP \($0)" }, (h.failureCount ?? 0) > 0 ? L("webhook_failures", h.failureCount ?? 0) : nil].compactMap { $0 }.joined(separator: " · "))
                                    .font(.caption).foregroundStyle(K.inkFaint).lineLimit(2)
                            }
                            Spacer()
                            Pill(text: L(h.enabled == true ? "common_enabled" : "common_disabled"), hue: h.enabled == true ? K.green : K.amber)
                        }
                    }
                }
            } else { LoadingView() }
        }
        .toolbar { ToolbarItem(placement: .primaryAction) { Button { creating = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("webhook_new")) } }
        .query(hooks, id: ws.id) { try await app.api.listWebhooks(workspaceId: ws.id) }
        .sheet(isPresented: $creating) { WebhookSheet(hook: nil) { Task { await hooks.reload() } } }
        .sheet(item: $editing) { WebhookSheet(hook: $0) { Task { await hooks.reload() } } }
    }
}

private struct WebhookSheet: View {
    let hook: WebhookResponse?
    let onChanged: () -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @Environment(\.dismiss) private var dismiss
    @State private var name = ""
    @State private var url = ""
    @State private var token = ""
    @State private var enabled = true
    @StateObject private var deliveries = Query<[WebhookDeliveryResponse]>()

    var body: some View {
        KNavStack {
            Form {
                TextField(L("common_name"), text: $name)
                TextField(L("common_url"), text: $url).keyboardType(.URL).textInputAutocapitalization(.never)
                TextField(L("webhook_secret"), text: $token).textInputAutocapitalization(.never)
                Toggle(L("common_enabled"), isOn: $enabled)
                if let h = hook {
                    Button(L("webhook_test")) {
                        Task { await app.run(success: L("webhook_test_sent")) { _ = try await app.api.testWebhook(workspaceId: ws.id, webhookId: h.id ?? ""); await deliveries.reload() } }
                    }
                    Section(L("webhook_deliveries")) {
                        ForEach(deliveries.data ?? [], id: \.id) { d in
                            HStack {
                                Image(systemName: d.success == true ? "checkmark.circle.fill" : "xmark.circle.fill").foregroundStyle(d.success == true ? K.green.vivid : K.rose.vivid)
                                Text(d.eventType ?? "")
                                Spacer()
                                Mono("\(d.statusCode.map { String($0) } ?? "—") · \(relativeTime(d.createdAt))")
                            }
                        }
                    }
                    Button(L("common_delete"), role: .destructive) {
                        Task { if await app.run({ try await app.api.deleteWebhook(workspaceId: ws.id, webhookId: h.id ?? ""); onChanged() }) { dismiss() } }
                    }
                }
            }
            .navigationTitle(L(hook == nil ? "webhook_new" : "common_edit")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_save")) {
                        let body = WebhookRequest(enabled: enabled, name: name, token: token.isEmpty ? nil : token, url: url)
                        Task {
                            let ok = await app.run {
                                if let h = hook { _ = try await app.api.updateWebhook(workspaceId: ws.id, webhookId: h.id ?? "", body: body) } else { _ = try await app.api.createWebhook(workspaceId: ws.id, body: body) }
                                onChanged()
                            }
                            if ok { dismiss() }
                        }
                    }
                    .disabled(name.isEmpty || url.isEmpty)
                }
            }
            .onAppear { name = hook?.name ?? ""; url = hook?.url ?? ""; token = hook?.token ?? ""; enabled = hook?.enabled ?? true }
            .query(deliveries, id: hook?.id ?? "") { hook == nil ? [] : ((try? await app.api.listWebhookDeliveries(workspaceId: ws.id, webhookId: hook?.id ?? "")) ?? []) }
        }
    }
}

private struct AuditSection: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var history = Query<[WorkspaceHistoryResponse]>()
    var body: some View {
        List {
            if let list = history.data {
                if list.isEmpty { Text(L("task_no_history")).foregroundStyle(K.inkFaint) }
                ForEach(list, id: \.id) { h in
                    HStack(alignment: .top) {
                        AvatarView(name: h.changedBy?.name, url: h.changedBy?.avatar, size: 28, profileId: h.changedBy?.id)
                        VStack(alignment: .leading) {
                            Text(L("common_changed_from_to", h.field ?? "", h.oldValue ?? "—", h.newValue ?? "—")).font(.subheadline)
                            Text("\(h.changedBy?.name ?? "") · \(relativeTime(h.createdAt))").font(.caption).foregroundStyle(K.inkFaint)
                        }
                    }
                }
            } else { LoadingView() }
        }
        .query(history, id: ws.id, topics: [.workspaces]) { try await app.api.listWorkspaceUpdateHistory(workspaceId: ws.id, limit: 100).items ?? [] }
    }
}

private struct AboutSection: View {
    @EnvironmentObject private var app: AppModel
    var body: some View {
        Form {
            KLabeled(L("app_name"), value: L("common_version", Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""))
            UpdateRow()
            Text(L("settings_server", app.serverURL))
            Text(L("about_body")).foregroundStyle(K.inkMuted)
            Link("kairso.com", destination: URL(string: "https://kairso.com")!)
        }
    }
}

struct WhatsNewView: View {
    @EnvironmentObject private var app: AppModel
    @StateObject private var list = Query<[WhatsNewReleaseResponse]>()
    var body: some View {
        List {
            if let releases = list.data {
                if releases.isEmpty { Text(L("whats_new_empty")).foregroundStyle(K.inkFaint) }
                ForEach(releases, id: \.id) { r in
                    Section {
                        ForEach(r.notes ?? [], id: \.id) { n in
                            HStack(alignment: .top) {
                                switch n.type?.rawValue {
                                case "bug_fix": Pill(text: L("whats_new_fix"), hue: K.rose)
                                case "improvement": Pill(text: L("whats_new_improvement"), hue: K.blue)
                                default: Pill(text: L("whats_new_feature"), hue: K.green)
                                }
                                Text(n.content ?? "")
                            }
                        }
                    } header: { HStack { Text(r.version ?? ""); Spacer(); Text(fmtDate(r.publishedAt)) } }
                }
            } else { LoadingView() }
        }
        .navigationTitle(L("nav_whats_new"))
        .query(list) { try await app.api.listWhatsNew(limit: 30).items ?? [] }
    }
}

/// A one-line or growing text field, chosen per form field.
@ViewBuilder
private func field(_ title: String, _ text: Binding<String>, multiline: Bool) -> some View {
    if multiline { KMultiField(title, text: text) } else { TextField(title, text: text) }
}
