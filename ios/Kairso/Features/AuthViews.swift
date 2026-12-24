import AuthenticationServices
import FirebaseAuth
import GoogleSignIn
import SwiftUI

/// Readable text for a sign-in failure, or nil when the user cancelled.
/// Firebase answers a wrong password and a password-less (Google-only) account
/// with the same INVALID_LOGIN_CREDENTIALS, so the hint mentions both.
func loginErrorMessage(_ error: Error) -> String? {
    let ns = error as NSError
    if ns.domain == ASAuthorizationError.errorDomain, ns.code == ASAuthorizationError.canceled.rawValue { return nil }
    if ns.domain == kGIDSignInErrorDomain, ns.code == GIDSignInError.canceled.rawValue { return nil }
    let rest = (error as? APIError)?.message ?? ""
    let auth = ns.domain == AuthErrorDomain ? AuthErrorCode(rawValue: ns.code) : nil
    switch (auth, rest) {
    case (.some(.emailAlreadyInUse), _), (_, "EMAIL_EXISTS"): return L("login_err_email_exists")
    case (.some(.weakPassword), _), (_, "WEAK_PASSWORD"): return L("login_err_weak_password")
    case (.some(.invalidEmail), _), (_, "INVALID_EMAIL"): return L("login_err_invalid_email")
    case (.some(.userDisabled), _), (_, "USER_DISABLED"): return L("login_err_disabled")
    case (.some(.invalidCredential), _), (.some(.wrongPassword), _), (.some(.userNotFound), _),
         (_, "INVALID_LOGIN_CREDENTIALS"), (_, "INVALID_PASSWORD"), (_, "EMAIL_NOT_FOUND"): return L("login_err_credentials")
    case (.some(.tooManyRequests), _), (_, "TOO_MANY_ATTEMPTS_TRY_LATER"): return L("login_err_too_many")
    case (.some(.networkError), _): return L("login_err_network")
    default:
        if ns.domain == NSURLErrorDomain { return L("login_err_network") }
        switch (error as? APIError)?.status {
        case 401: return L("login_err_credentials")
        case 409: return L("login_err_email_exists")
        case 410: return L("login_err_link")
        case 429: return L("login_err_too_many")
        default: break
        }
        // Kairso explains its own refusals (sign-up closed, wrong setup code…); Firebase sends a bare code.
        if rest.contains(" ") { return rest }
        return L("login_failed", error.localizedDescription)
    }
}

struct LoginView: View {
    @EnvironmentObject private var app: AppModel
    @Environment(\.colorScheme) private var colorScheme
    @State private var register = false
    @State private var email = ""
    @State private var password = ""
    @State private var confirm = ""
    @State private var busy = false
    @State private var error: String?
    @State private var info: String?
    /// Set when the account must choose a Kairso password before it can get in.
    @State private var passwordToken: String?
    @State private var oldPassword = ""
    @State private var setupCode = ""
    @State private var methods: MethodsResponse?
    @State private var tokenSheet = false
    @State private var serverSheet = false
    @FocusState private var focus: Field?

    private enum Field { case email, password, confirm }

    var body: some View {
        Group {
            if passwordToken != nil { newPasswordForm } else { signInForm }
        }
        .background(K.bg.ignoresSafeArea())
        .task(id: app.serverURL) {
            methods = nil
            methods = try? await app.auth.methods()
        }
    }

    /// Accounts from before Kairso passwords choose a new one here before they get in.
    private var newPasswordForm: some View {
        ScrollView {
            VStack(spacing: 20) {
                Text(L("login_new_pw_title")).font(.title.bold()).multilineTextAlignment(.center)
                Text(L("login_new_pw_desc")).font(.subheadline).foregroundStyle(.secondary).multilineTextAlignment(.center)
                VStack(spacing: 0) {
                    field(icon: "lock") {
                        SecureField(L("password_new"), text: $password).textContentType(.newPassword)
                            .focused($focus, equals: .password).submitLabel(.next).onSubmit { focus = .confirm }
                    }
                    Divider().padding(.leading, 52)
                    field(icon: "lock.rotation") {
                        SecureField(L("login_confirm_password"), text: $confirm).textContentType(.newPassword)
                            .focused($focus, equals: .confirm).submitLabel(.go).onSubmit(saveNewPassword)
                    }
                }
                .background(K.surface, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
                if let error {
                    Label(error, systemImage: "exclamationmark.circle.fill").font(.footnote).foregroundStyle(.red)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                primaryButton(L("login_new_pw_submit"), action: saveNewPassword)
                Button(L("common_cancel")) {
                    passwordToken = nil
                    (password, confirm, oldPassword, error) = ("", "", "", nil)
                }
                .font(.subheadline).disabled(busy)
            }
            .padding(24)
            .padding(.top, 32)
            .frame(maxWidth: 440)
            .frame(maxWidth: .infinity)
        }
        .kScrollDismissesKeyboard()
    }

    private func saveNewPassword() {
        guard !busy, let token = passwordToken else { return }
        if password.count < 8 { error = L("login_pw_too_short"); return }
        if password == oldPassword { error = L("login_new_pw_same"); return }
        if password != confirm { error = L("login_pw_mismatch"); return }
        attempt { settle(try await app.auth.setPassword(token: token, newPassword: password)) }
    }

    /// Moves on from a sign-in; a finished one leaves this screen by itself.
    private func settle(_ step: SignInStep) {
        switch step {
        case .done: break
        case .newPassword(let token):
            (oldPassword, password, confirm) = (password, "", "")
            passwordToken = token
        case .emailSent: info = L("login_check_email", email)
        }
    }

    private func primaryButton(_ title: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 8) {
                if busy { ProgressView().tint(K.onAccent) }
                Text(title).font(.body.weight(.semibold))
            }
            .frame(maxWidth: .infinity, minHeight: 52)
            .foregroundStyle(K.onAccent)
            .background(K.accent, in: Capsule())
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .opacity(busy ? 0.7 : 1)
        .disabled(busy)
    }

    private var signInForm: some View {
        ScrollView {
            VStack(spacing: 28) {
                VStack(spacing: 10) {
                    Image("LogoMark").resizable().frame(width: 64, height: 64)
                        .clipShape(RoundedRectangle(cornerRadius: 15, style: .continuous))
                    Text(L(register ? "login_register_title" : "login_title")).font(.title.bold()).multilineTextAlignment(.center)
                    Text(L("login_subtitle")).font(.subheadline).foregroundStyle(.secondary).multilineTextAlignment(.center)
                }
                .padding(.top, 32)

                if methods?.firebase == true {
                    // Social sign-in first: one tap, same size and shape.
                    VStack(spacing: 12) {
                        SignInWithAppleButton(.continue) { request in
                            app.auth.prepareApple(request)
                        } onCompletion: { result in
                            switch result {
                            case .success(let auth): attempt { settle(try await app.auth.completeApple(auth)) }
                            case .failure(let e): error = loginErrorMessage(e)
                            }
                        }
                        .signInWithAppleButtonStyle(colorScheme == .dark ? .white : .black)
                        .frame(height: 52)
                        .clipShape(Capsule())

                        GoogleButton { attempt { settle(try await app.auth.signInWithGoogle()) } }
                    }

                    HStack(spacing: 12) {
                        VStack { Divider() }
                        Text(L("login_or_email")).font(.footnote).foregroundStyle(.secondary).fixedSize()
                        VStack { Divider() }
                    }
                }

                VStack(spacing: 14) {
                    VStack(spacing: 0) {
                        field(icon: "envelope") {
                            TextField(L("login_email"), text: $email)
                                .textContentType(.username).keyboardType(.emailAddress).textInputAutocapitalization(.never).autocorrectionDisabled()
                                .focused($focus, equals: .email).submitLabel(.next).onSubmit { focus = .password }
                        }
                        Divider().padding(.leading, 52)
                        field(icon: "lock") {
                            SecureField(L("login_password"), text: $password)
                                .textContentType(register ? .newPassword : .password)
                                .focused($focus, equals: .password).submitLabel(register ? .next : .go)
                                .onSubmit { if register { focus = .confirm } else { submit() } }
                        }
                        if register {
                            Divider().padding(.leading, 52)
                            field(icon: "lock.rotation") {
                                SecureField(L("login_confirm_password"), text: $confirm)
                                    .textContentType(.newPassword).focused($focus, equals: .confirm).submitLabel(.go).onSubmit(submit)
                            }
                            if methods?.setupRequired == true {
                                Divider().padding(.leading, 52)
                                field(icon: "key") {
                                    TextField(L("login_setup_code"), text: $setupCode)
                                        .textInputAutocapitalization(.never).autocorrectionDisabled()
                                }
                            }
                        }
                    }
                    .background(K.surface, in: RoundedRectangle(cornerRadius: 16, style: .continuous))

                    if register, methods?.setupRequired == true {
                        Text(L("login_setup_code_hint")).font(.footnote).foregroundStyle(.secondary)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    if let error {
                        Label(error, systemImage: "exclamationmark.circle.fill").font(.footnote).foregroundStyle(.red)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    if let info {
                        Label(info, systemImage: "checkmark.circle.fill").font(.footnote).foregroundStyle(.green)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }

                    primaryButton(L(register ? "login_sign_up" : "login_sign_in"), action: submit)

                    if !register {
                        Button(L("login_forgot")) {
                            if methods?.emailReset == false { error = L("login_reset_ask_admin"); return }
                            if email.isEmpty { error = L("login_enter_email_first"); return }
                            attempt { try await app.auth.sendPasswordReset(email: email); info = L("login_reset_sent", email) }
                        }
                        .font(.subheadline)
                    }
                }

                VStack(spacing: 14) {
                    Button(L(register ? "login_have_account" : "login_no_account")) { register.toggle(); error = nil; info = nil }
                        .font(.subheadline.weight(.medium))
                    Menu {
                        Button { tokenSheet = true } label: { Label(L("login_token"), systemImage: "key") }
                        Button { serverSheet = true } label: {
                            Label(L("login_server") + " · " + app.serverURL.replacingOccurrences(of: "https://", with: ""), systemImage: "server.rack")
                        }
                    } label: {
                        Label(L("login_more_options"), systemImage: "ellipsis.circle").font(.footnote)
                    }
                    .tint(.secondary)
                    Text(L("login_terms")).font(.caption2).foregroundStyle(.tertiary).multilineTextAlignment(.center)
                }
            }
            .padding(.horizontal, 24)
            .padding(.bottom, 24)
            .frame(maxWidth: 440)
            .frame(maxWidth: .infinity)
        }
        .kScrollDismissesKeyboard()
        .sheet(isPresented: $tokenSheet) {
            FormSheet(title: L("login_token"), fields: [FieldSpec(id: "t", label: L("login_token_label"), keyboard: .asciiCapable, required: true, hint: L("login_token_hint"))], confirm: L("login_sign_in")) {
                app.auth.signIn(token: $0["t"] ?? "")
            }
        }
        .sheet(isPresented: $serverSheet) {
            FormSheet(title: L("login_server"), fields: [FieldSpec(id: "u", label: L("common_url"), initial: app.serverURL, keyboard: .URL, required: true, hint: L("login_server_hint"))]) { v in
                let u = v["u"] ?? ""
                app.credentials.setServer(u.hasPrefix("http") ? u : "https://\(u)")
            }
        }
    }

    private func field<F: View>(icon: String, @ViewBuilder _ content: () -> F) -> some View {
        HStack(spacing: 14) {
            Image(systemName: icon).foregroundStyle(.secondary).frame(width: 22)
            content()
        }
        .padding(.horizontal, 16)
        .frame(minHeight: 52)
    }

    private func submit() {
        guard !busy else { return }
        if email.isEmpty || password.isEmpty {
            error = L("login_enter_credentials")
            focus = email.isEmpty ? .email : .password
            return
        }
        focus = nil
        if register {
            if password.count < 8 { error = L("login_pw_too_short"); return }
            if password != confirm { error = L("login_pw_mismatch"); return }
            attempt { settle(try await app.auth.signUp(email: email, password: password, setupCode: setupCode)) }
        } else {
            attempt { settle(try await app.auth.signIn(email: email, password: password)) }
        }
    }

    private func attempt(_ block: @escaping () async throws -> Void) {
        error = nil
        info = nil
        busy = true
        Task {
            defer { busy = false }
            do { try await block() } catch { self.error = loginErrorMessage(error) }
        }
    }
}

/// "Sign in with Google" drawn to Google's branding rules (full-color G on a
/// neutral button), sized to match the system Apple button.
private struct GoogleButton: View {
    let action: () -> Void
    @Environment(\.colorScheme) private var colorScheme
    var body: some View {
        Button(action: action) {
            HStack(spacing: 10) {
                Image("GoogleG").resizable().frame(width: 18, height: 18)
                Text(L("login_google")).font(.body.weight(.semibold))
            }
            .frame(maxWidth: .infinity, minHeight: 52)
            .foregroundStyle(colorScheme == .dark ? Color(white: 0.89) : Color(white: 0.12))
            .background(colorScheme == .dark ? Color(white: 0.075) : .white, in: Capsule())
            .overlay(Capsule().strokeBorder(colorScheme == .dark ? Color(white: 0.56) : Color(white: 0.45), lineWidth: 1))
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
    }
}

/// The user's workspaces and pending invitations; shown after sign-in and from the workspace menu.
struct WorkspacePickerView: View {
    let embedded: Bool
    @EnvironmentObject private var app: AppModel
    @StateObject private var workspaces = Query<[WorkspaceResponse]>()
    @StateObject private var invitations = Query<[WorkspaceInvitationSummaryResponse]>()
    @State private var creating = false
    @State private var withSample = true

    var body: some View {
        List {
            Section { Text(L("ws_choose_hint")).font(.subheadline).foregroundStyle(K.inkMuted) }
            if let inv = invitations.data, !inv.isEmpty {
                Section(L("ws_invitations")) {
                    ForEach(inv, id: \.id) { i in
                        VStack(alignment: .leading, spacing: 8) {
                            HStack {
                                AvatarView(name: i.workspaceName, size: 36)
                                VStack(alignment: .leading) {
                                    Text(i.workspaceName ?? "").font(.headline)
                                    Text(L("ws_invited_by", i.inviterName ?? i.inviterAlias ?? "", roleLabel(i.role?.rawValue))).font(.caption).foregroundStyle(K.inkFaint)
                                }
                            }
                            HStack {
                                Button(L("ws_accept")) {
                                    Task { await app.run { _ = try await app.api.acceptWorkspaceInvitation(workspaceId: i.workspaceId ?? "", invitationId: i.id ?? ""); await reload() } }
                                }.buttonStyle(.borderedProminent)
                                Button(L("ws_decline"), role: .destructive) {
                                    Task { await app.run { _ = try await app.api.rejectWorkspaceInvitation(workspaceId: i.workspaceId ?? "", invitationId: i.id ?? ""); await reload() } }
                                }.buttonStyle(.bordered)
                            }
                        }
                    }
                }
            }
            Section(L("nav_section_workspace")) {
                if let list = workspaces.data {
                    if list.isEmpty { Text(L("ws_none")).foregroundStyle(K.inkFaint) }
                    ForEach(list, id: \.id) { w in
                        Button { app.workspaceId = w.id } label: {
                            HStack(spacing: 12) {
                                AvatarView(name: w.name, url: w.avatar, size: 36, seed: w.id)
                                Text(w.name ?? "").foregroundStyle(K.ink)
                                Spacer()
                                if w.id == app.workspaceId { Image(systemName: "checkmark").foregroundStyle(K.accent) }
                            }
                        }
                    }
                } else if let e = workspaces.error {
                    ErrorStateView(error: e) { Task { await workspaces.reload() } }
                } else {
                    ProgressView()
                }
            }
        }
        .navigationTitle(L("ws_choose"))
        .toolbar {
            ToolbarItem(placement: .primaryAction) { Button { withSample = true; creating = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("ws_create")) }
            if !embedded {
                ToolbarItem(placement: .navigationBarLeading) {
                    Button(L("nav_sign_out")) { Task { await app.signOut() } }
                }
            }
        }
        .query(workspaces, topics: [.workspaces]) { try await app.api.listWorkspaces(limit: 100).items ?? [] }
        .query(invitations, topics: [.workspaces, .notifications]) {
            try await app.api.listMyWorkspaceInvitations(limit: 50).items?.filter { $0.status == nil || $0.status == "pending" } ?? []
        }
        .refreshable { await reload() }
        .sheet(isPresented: $creating) {
            FormSheet(title: L("ws_create"), fields: [FieldSpec(id: "name", label: L("ws_create_hint"), required: true)], confirm: L("common_create"), extra: {
                Section {
                    Toggle(L("ws_create_sample"), isOn: $withSample)
                } footer: {
                    Text(L("ws_create_sample_hint"))
                }
            }) { v in
                let sample = withSample
                Task { await app.run { let w = try await app.api.createWorkspace(body: CreateWorkspaceRequest(name: v["name"], withSampleData: sample)); app.workspaceId = w.id } }
            }
        }
    }

    private func reload() async {
        await workspaces.reload()
        await invitations.reload()
    }
}
