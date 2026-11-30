import Foundation

/// Firebase Authentication over its REST API (Identity Toolkit), used when the
/// app has no GoogleService-Info.plist. It needs only the project's public web
/// API key and returns the same Firebase ID token the SDK would.
enum FirebaseREST {
    static let apiKey = (Bundle.main.object(forInfoDictionaryKey: "KairsoFirebaseAPIKey") as? String).flatMap { $0.isEmpty ? nil : $0 }
        ?? "AIzaSyAMf5IWMDzIyl2-OiNEyPymJrL-EHnRC-k"

    private struct TokenReply: Decodable { let idToken: String? }
    private struct ErrorReply: Decodable { struct E: Decodable { let message: String? }; let error: E? }

    private static func call(_ method: String, _ body: [String: Any]) async throws -> String? {
        var req = URLRequest(url: URL(string: "https://identitytoolkit.googleapis.com/v1/accounts:\(method)?key=\(apiKey)")!)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try JSONSerialization.data(withJSONObject: body)
        let (data, resp) = try await URLSession.shared.data(for: req)
        guard (resp as? HTTPURLResponse)?.statusCode == 200 else {
            let msg = (try? JSONDecoder().decode(ErrorReply.self, from: data))?.error?.message ?? "Firebase error"
            // e.g. INVALID_LOGIN_CREDENTIALS, EMAIL_EXISTS: turned into readable text by loginErrorMessage.
            throw APIError(status: (resp as? HTTPURLResponse)?.statusCode ?? 0, message: String(msg.split(separator: " ").first ?? ""))
        }
        return try? JSONDecoder().decode(TokenReply.self, from: data).idToken
    }

    static func signIn(email: String, password: String) async throws -> String {
        guard let t = try await call("signInWithPassword", ["email": email, "password": password, "returnSecureToken": true]) else { throw APIError(status: 0, message: "No ID token") }
        return t
    }

    static func signUp(email: String, password: String) async throws -> String {
        guard let t = try await call("signUp", ["email": email, "password": password, "returnSecureToken": true]) else { throw APIError(status: 0, message: "No ID token") }
        _ = try? await call("sendOobCode", ["requestType": "VERIFY_EMAIL", "idToken": t])
        return t
    }

    static func sendPasswordReset(email: String) async throws {
        _ = try await call("sendOobCode", ["requestType": "PASSWORD_RESET", "email": email])
    }

    /// Sign in with an identity provider's ID token (apple.com, google.com).
    static func signIn(provider: String, idToken: String, nonce: String? = nil) async throws -> String {
        var post = "id_token=\(idToken)&providerId=\(provider)"
        if let nonce { post += "&nonce=\(nonce)" }
        guard let t = try await call("signInWithIdp", ["postBody": post, "requestUri": "http://localhost", "returnIdpCredential": true, "returnSecureToken": true]) else {
            throw APIError(status: 0, message: "No ID token")
        }
        return t
    }
}
