import SwiftUI

/// A member's profile. The user's own (`userId` nil or theirs) also has the account menu, their pay
/// and their bank accounts to edit; someone else's never shows pay.
struct ProfileView: View {
    let userId: String?
    @EnvironmentObject private var ws: WorkspaceContext

    var body: some View {
        Group {
            if let id = userId, id != ws.me?.id { MemberProfile(userId: id) } else { OwnProfile() }
        }
        .navigationTitle(L("settings_profile"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

private struct OwnProfile: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @State private var confirmSignOut = false

    var body: some View {
        let u = ws.me
        let p = MemberProfileResponse(alias: u?.alias, avatar: u?.avatar, bio: u?.bio, birthday: u?.birthday, email: u?.email, name: u?.name,
                                      nickname: u?.nickname, phone: u?.phone, role: ws.role.flatMap(WorkspaceRole.init(rawValue:)), userId: u?.id)
        MyPayList {
            ProfileHeader(p: p)
            Section {
                item("settings_notifications", "bell", K.rose, .settingsSection("notifications"))
                item("nav_settings", "gearshape", K.blue, .settings)
                item("nav_members", "person.3", K.violet, .settingsSection("members"))
                item("nav_whats_new", "sparkles", K.amber, .whatsNew)
                Button(role: .destructive) { confirmSignOut = true } label: {
                    HStack(spacing: 12) {
                        IconTile(systemImage: "rectangle.portrait.and.arrow.right", hue: K.rose)
                        Text(L("nav_sign_out")).foregroundStyle(K.danger)
                    }
                }
                .confirmationDialog(L("nav_sign_out_confirm"), isPresented: $confirmSignOut, titleVisibility: .visible) {
                    Button(L("nav_sign_out"), role: .destructive) { Task { await app.signOut() } }
                }
            }
            ProfileInfo(p: p) { router.go(.settingsSection("profile")) }
        }
    }

    private func item(_ label: String, _ icon: String, _ hue: Hue, _ route: Route) -> some View {
        Button { router.go(route) } label: {
            HStack(spacing: 12) { IconTile(systemImage: icon, hue: hue); Text(L(label)).foregroundStyle(K.ink) }
        }
    }
}

private struct MemberProfile: View {
    let userId: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var profile = Query<MemberProfileResponse>()
    @StateObject private var accounts = Query<[BankAccountResponse]>()
    @State private var showingQR: BankAccountResponse?

    var body: some View {
        Group {
            if profile.data == nil, (profile.error as? APIError)?.status == 404 {
                EmptyStateView(text: L("profile_not_found"), systemImage: "person.crop.circle.badge.questionmark")
            } else {
                QueryView(query: profile) { p in
                    List {
                        ProfileHeader(p: p)
                        ProfileInfo(p: p)
                        if ws.payrollOn {
                            Section(L("bank_accounts")) {
                                QueryView(query: accounts) { list in
                                    if list.isEmpty { Text(L("bank_none")).foregroundStyle(K.inkFaint) }
                                    ForEach(list) { a in
                                        HStack {
                                            BankAccountLabel(a: a)
                                            Spacer()
                                            BankQRButton(a: a) { showingQR = a }
                                            Button {
                                                UIPasteboard.general.string = a.accountNumber
                                                app.toast = L("profile_account_copied")
                                            } label: { Image(systemName: "doc.on.doc") }
                                                .buttonStyle(.borderless)
                                                .accessibilityLabel(L("common_copy"))
                                        }
                                    }
                                }
                            }
                        }
                    }
                    .refreshable { await profile.reload(); await accounts.reload() }
                }
            }
        }
        .sheet(item: $showingQR) { BankQRSheet(a: $0) }
        .query(profile, id: ws.id + userId, topics: [.members]) { try await app.api.aMembersProfile(workspaceId: ws.id, userId: userId) }
        .query(accounts, id: "\(ws.id)\(userId)\(ws.payrollOn)", topics: [.payroll]) { !ws.payrollOn ? [] : try await app.api.aMembersBankAccounts(workspaceId: ws.id, memberId: userId) }
    }
}

private struct ProfileHeader: View {
    let p: MemberProfileResponse
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var roles = Query<[RoleResponse]>()

    var body: some View {
        Section {
            HStack(spacing: 14) {
                AvatarView(name: p.name, url: p.avatar, size: 72)
                VStack(alignment: .leading, spacing: 4) {
                    Text(p.name ?? "").font(.title3.bold()).foregroundStyle(K.ink)
                    Text([p.alias.map { "@\($0)" }, p.nickname].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · "))
                        .font(.subheadline).foregroundStyle(K.inkFaint)
                    if let r = p.role?.rawValue { Pill(text: roleLabel(r), hue: r == "holder" ? K.violet : r == "admin" ? K.blue : K.green) }
                    RoleChips(held: rolesByMember(roles.data)[p.userId ?? ""] ?? [])
                }
            }
            .padding(.vertical, 6)
            .query(roles, id: ws.id, topics: [.roles, .members]) { try await app.api.listCustomRoles(workspaceId: ws.id) }
        }
    }
}

private struct ProfileInfo: View {
    let p: MemberProfileResponse
    var onEdit: (() -> Void)?

    var body: some View {
        Section {
            row("common_email", p.email, url: "mailto:")
            row("profile_phone", p.phone, url: "tel:")
            row("profile_birthday", p.birthday.flatMap { $0.isEmpty ? nil : fmtDate($0) })
            row("profile_bio", p.bio)
        } header: {
            HStack {
                Text(L("profile_info"))
                Spacer()
                if let onEdit { Button(L("common_edit"), action: onEdit).font(.footnote).textCase(nil) }
            }
        }
    }

    private func row(_ label: String, _ value: String?, url scheme: String? = nil) -> some View {
        HStack(alignment: .firstTextBaseline) {
            Text(L(label)).foregroundStyle(K.inkMuted)
            Spacer(minLength: 16)
            if let value, !value.isEmpty {
                if let scheme, let link = URL(string: scheme + value.filter { !$0.isWhitespace }) {
                    Link(value, destination: link).foregroundStyle(K.accentInk)
                } else {
                    Text(value).multilineTextAlignment(.trailing)
                }
            } else {
                Text("—").foregroundStyle(K.inkFaint)
            }
        }
    }
}

struct BankAccountLabel: View {
    let a: BankAccountResponse
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text([a.bankName, a.accountNumber].compactMap { $0 }.joined(separator: " ")).foregroundStyle(K.ink)
            Text([a.accountHolder, a.branch].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
            if a.isPrimary == true { Pill(text: L("bank_primary"), hue: K.green) }
        }
    }
}
