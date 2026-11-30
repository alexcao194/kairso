import AuthenticationServices
import CryptoKit
import FirebaseAuth
import FirebaseCore
import Foundation
import GoogleSignIn
import UIKit

/// Signs in with Firebase (email, Google, Apple), then trades the Firebase ID
/// token for Kairso's own JWT pair at `POST /v1/auth/firebase/login`.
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

    func signIn(email: String, password: String) async throws {
        let e = email.trimmingCharacters(in: .whitespaces)
        if useSDK {
            let r = try await Auth.auth().signIn(withEmail: e, password: password)
            try await exchange(r.user)
        } else {
            try await exchange(idToken: FirebaseREST.signIn(email: e, password: password))
        }
    }

    func signUp(email: String, password: String) async throws {
        let e = email.trimmingCharacters(in: .whitespaces)
        if useSDK {
            let r = try await Auth.auth().createUser(withEmail: e, password: password)
            try? await r.user.sendEmailVerification()
            try await exchange(r.user)
        } else {
            try await exchange(idToken: FirebaseREST.signUp(email: e, password: password))
        }
    }

    func sendPasswordReset(email: String) async throws {
        let e = email.trimmingCharacters(in: .whitespaces)
        if useSDK { try await Auth.auth().sendPasswordReset(withEmail: e) } else { try await FirebaseREST.sendPasswordReset(email: e) }
    }

    func signInWithGoogle() async throws {
        guard let clientID = FirebaseApp.app()?.options.clientID ?? (Bundle.main.object(forInfoDictionaryKey: "GIDClientID") as? String) else {
            throw APIError(status: 0, message: "Google Sign-In needs GoogleService-Info.plist (CLIENT_ID)")
        }
        GIDSignIn.sharedInstance.configuration = GIDConfiguration(clientID: clientID)
        guard let root = UIApplication.shared.connectedScenes.compactMap({ ($0 as? UIWindowScene)?.keyWindow?.rootViewController }).first else { return }
        let result = try await GIDSignIn.sharedInstance.signIn(withPresenting: root)
        guard let idToken = result.user.idToken?.tokenString else { throw APIError(status: 0, message: "Google returned no ID token") }
        if useSDK {
            let cred = GoogleAuthProvider.credential(withIDToken: idToken, accessToken: result.user.accessToken.tokenString)
            let r = try await Auth.auth().signIn(with: cred)
            try await exchange(r.user)
        } else {
            try await exchange(idToken: FirebaseREST.signIn(provider: "google.com", idToken: idToken))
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
    func completeApple(_ authorization: ASAuthorization) async throws {
        guard let apple = authorization.credential as? ASAuthorizationAppleIDCredential,
              let tokenData = apple.identityToken, let token = String(data: tokenData, encoding: .utf8),
              let nonce = appleNonce else {
            throw APIError(status: 0, message: "Apple returned no identity token")
        }
        if useSDK {
            let cred = OAuthProvider.appleCredential(withIDToken: token, rawNonce: nonce, fullName: apple.fullName)
            let r = try await Auth.auth().signIn(with: cred)
            try await exchange(r.user)
        } else {
            try await exchange(idToken: FirebaseREST.signIn(provider: "apple.com", idToken: token, nonce: nonce))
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

    private func exchange(_ user: User) async throws {
        try await exchange(idToken: user.getIDToken(forcingRefresh: true))
    }

    private func exchange(idToken: String) async throws {
        let res = try await api.loginWithFirebase(body: FirebaseLoginRequest(idToken: idToken))
        guard let access = res.accessToken else { throw APIError(status: 0, message: "No access token") }
        credentials.setTokens(access: access, refresh: res.refreshToken)
        Telemetry.setUser(res.user?.id)
        Telemetry.event("login")
    }

    private static func randomNonce(length: Int = 32) -> String {
        let chars = Array("0123456789ABCDEFGHIJKLMNOPQRSTUVXYZabcdefghijklmnopqrstuvwxyz-._")
        return String((0..<length).map { _ in chars[Int.random(in: 0..<chars.count)] })
    }

    private static func sha256(_ input: String) -> String {
        SHA256.hash(data: Data(input.utf8)).map { String(format: "%02x", $0) }.joined()
    }
}
