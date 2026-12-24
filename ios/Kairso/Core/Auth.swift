import AuthenticationServices
import CryptoKit
import FirebaseAuth
import FirebaseCore
import Foundation
import GoogleSignIn
import UIKit

/// What a sign-in led to.
enum SignInStep {
    case done
    /// The account has no Kairso password yet: choose one with this one-time token to get in.
    case newPassword(token: String)
    /// Finish from the link sent by email.
    case emailSent
}

/// Signs in with a Kairso email and password, or with Google or Apple through Firebase
/// when the server has it (the Firebase ID token is traded for Kairso's own JWT pair).
@MainActor
final class AuthService {
    private let api: KairsoAPI
    private let credentials: Credentials
    private var appleNonce: String?

    init(api: KairsoAPI, credentials: Credentials) {
        self.api = api
        self.credentials = credentials
    }

    /// The Firebase SDK is configured from GoogleService-Info.plist (needed for
    /// push and Google sign-in). Without it, sign-in goes through [FirebaseREST].
    static func configureFirebase() {
        guard FirebaseApp.app() == nil, hasNativeConfig else { return }
        FirebaseApp.configure()
    }

    static var hasNativeConfig: Bool { Bundle.main.path(forResource: "GoogleService-Info", ofType: "plist") != nil }
    private var useSDK: Bool { FirebaseApp.app() != nil }

    /// What the current server offers for sign-in. Servers from before Kairso passwords only know Firebase.
    func methods() async throws -> MethodsResponse {
        do {
            return try await api.signInMethods()
        } catch let e as APIError where e.status == 404 {
            return MethodsResponse(emailReset: false, firebase: true, setupRequired: false)
        }
    }

    func signIn(email: String, password: String) async throws -> SignInStep {
        let e = email.trimmingCharacters(in: .whitespaces)
        do {
            return try finish(await api.loginWithPassword(body: PasswordLoginRequest(email: e, password: password)))
        } catch let err as APIError where err.status == 401 || err.status == 404 {
            // Accounts from before Kairso passwords: check with Firebase one last time. The server
            // then asks for a new password instead of starting a session.
            guard try await methods().firebase == true else { throw err }
        }
        guard useSDK else { return try await exchange(idToken: FirebaseREST.signIn(email: e, password: password)) }
        let step = try await exchange(Auth.auth().signIn(withEmail: e, password: password).user)
        try? Auth.auth().signOut()
        return step
    }

    func signUp(email: String, password: String, setupCode: String) async throws -> SignInStep {
        let code = setupCode.trimmingCharacters(in: .whitespaces)
        return try finish(await api.registerWithPassword(body: SignUpRequest(email: email.trimmingCharacters(in: .whitespaces), password: password, setupCode: code.isEmpty ? nil : code)))
    }

    /// Emails a reset link; the link opens the web app.
    func sendPasswordReset(email: String) async throws {
        try await api.forgotPassword(body: ForgotPasswordRequest(email: email.trimmingCharacters(in: .whitespaces)))
    }

    /// Finishes [SignInStep.newPassword].
    func setPassword(token: String, newPassword: String) async throws -> SignInStep {
        try finish(await api.setPassword(body: SetPasswordRequest(newPassword: newPassword, token: token)))
    }

    /// Changes the password, or adds one; this device keeps its session.
    func changePassword(current: String, newPassword: String) async throws {
        let res = try await api.changePassword(body: ChangePasswordRequest(currentPassword: current.isEmpty ? nil : current, newPassword: newPassword))
        if let access = res.accessToken { credentials.setTokens(access: access, refresh: res.refreshToken) }
    }

    func signInWithGoogle() async throws -> SignInStep {
        guard let clientID = FirebaseApp.app()?.options.clientID ?? (Bundle.main.object(forInfoDictionaryKey: "GIDClientID") as? String) else {
            throw APIError(status: 0, message: "Google Sign-In needs GoogleService-Info.plist (CLIENT_ID)")
        }
        GIDSignIn.sharedInstance.configuration = GIDConfiguration(clientID: clientID)
        guard let root = UIApplication.shared.connectedScenes.compactMap({ ($0 as? UIWindowScene)?.keyWindow?.rootViewController }).first else { return .done }
        let result = try await GIDSignIn.sharedInstance.signIn(withPresenting: root)
        guard let idToken = result.user.idToken?.tokenString else { throw APIError(status: 0, message: "Google returned no ID token") }
        if useSDK {
            let cred = GoogleAuthProvider.credential(withIDToken: idToken, accessToken: result.user.accessToken.tokenString)
            let r = try await Auth.auth().signIn(with: cred)
            return try await exchange(r.user)
        } else {
            return try await exchange(idToken: FirebaseREST.signIn(provider: "google.com", idToken: idToken))
        }
    }

    /// Fill the request of the system Sign in with Apple button (scopes and a hashed nonce).
    func prepareApple(_ request: ASAuthorizationAppleIDRequest) {
        let nonce = Self.randomNonce()
        appleNonce = nonce
        request.requestedScopes = [.fullName, .email]
        request.nonce = Self.sha256(nonce)
    }

    /// Finish Sign in with Apple from the button's completion.
    func completeApple(_ authorization: ASAuthorization) async throws -> SignInStep {
        guard let apple = authorization.credential as? ASAuthorizationAppleIDCredential,
              let tokenData = apple.identityToken, let token = String(data: tokenData, encoding: .utf8),
              let nonce = appleNonce else {
            throw APIError(status: 0, message: "Apple returned no identity token")
        }
        if useSDK {
            let cred = OAuthProvider.appleCredential(withIDToken: token, rawNonce: nonce, fullName: apple.fullName)
            let r = try await Auth.auth().signIn(with: cred)
            return try await exchange(r.user)
        } else {
            return try await exchange(idToken: FirebaseREST.signIn(provider: "apple.com", idToken: token, nonce: nonce))
        }
    }

    /// A pasted personal API key (`ksk_…`) or an access token copied from the web app.
    func signIn(token raw: String) {
        let t = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if t.hasPrefix("ksk_") { credentials.setAPIKey(t) } else { credentials.setTokens(access: t, refresh: nil) }
    }

    func signOut() {
        if useSDK { try? Auth.auth().signOut() }
        GIDSignIn.sharedInstance.signOut()
        Telemetry.setUser(nil)
        credentials.clear()
    }

    private func exchange(_ user: User) async throws -> SignInStep {
        try await exchange(idToken: user.getIDToken(forcingRefresh: true))
    }

    private func exchange(idToken: String) async throws -> SignInStep {
        try finish(await api.loginWithFirebase(body: FirebaseLoginRequest(idToken: idToken, passwordSetup: true)))
    }

    private func finish(_ res: LoginResponse) throws -> SignInStep {
        if let token = res.passwordToken, !token.isEmpty { return .newPassword(token: token) }
        if res.emailSent == true { return .emailSent }
        guard let access = res.accessToken else { throw APIError(status: 0, message: "No access token") }
        credentials.setTokens(access: access, refresh: res.refreshToken)
        Telemetry.setUser(res.user?.id)
        Telemetry.event("login")
        return .done
    }

    private static func randomNonce(length: Int = 32) -> String {
        let chars = Array("0123456789ABCDEFGHIJKLMNOPQRSTUVXYZabcdefghijklmnopqrstuvwxyz-._")
        return String((0..<length).map { _ in chars[Int.random(in: 0..<chars.count)] })
    }

    private static func sha256(_ input: String) -> String {
        SHA256.hash(data: Data(input.utf8)).map { String(format: "%02x", $0) }.joined()
    }
}
