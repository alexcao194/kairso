import Foundation
import Security

/// Default server; users can point the app at a self-hosted Kairso on the sign-in screen.
let defaultServerURL = "https://app.kairso.com"

/// Small Keychain wrapper for the tokens.
enum Keychain {
    private static let service = "com.kairso.app"

    static func get(_ key: String) -> String? {
        let q: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service,
                                kSecAttrAccount as String: key, kSecReturnData as String: true, kSecMatchLimit as String: kSecMatchLimitOne]
        var out: AnyObject?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let d = out as? Data else { return nil }
        return String(data: d, encoding: .utf8)
    }

    static func set(_ key: String, _ value: String?) {
        let base: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service, kSecAttrAccount as String: key]
        SecItemDelete(base as CFDictionary)
        guard let value else { return }
        var add = base
        add[kSecValueData as String] = Data(value.utf8)
        add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlock
        SecItemAdd(add as CFDictionary, nil)
    }
}

/// Thread-safe credentials read by the HTTP layer on any thread.
final class Credentials: @unchecked Sendable {
    private let lock = NSLock()
    private var _server: String
    private var _access: String?
    private var _refresh: String?
    private var _apiKey: String?
    /// Called on the main actor whenever sign-in state changes; `expired` is true when the session died.
    var onChange: (@MainActor (_ expired: Bool) -> Void)?

    init() {
        _server = UserDefaults.standard.string(forKey: "server_url") ?? defaultServerURL
        _access = Keychain.get("access_token")
        _refresh = Keychain.get("refresh_token")
        _apiKey = Keychain.get("api_key")
    }

    var serverURL: String { lock.withLock { _server } }
    var accessToken: String? { lock.withLock { _access } }
    var refreshToken: String? { lock.withLock { _refresh } }
    var apiKey: String? { lock.withLock { _apiKey } }
    var isSignedIn: Bool { lock.withLock { _access != nil || _apiKey != nil } }

    func setServer(_ url: String) {
        let v = url.trimmingCharacters(in: .whitespacesAndNewlines).trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        lock.withLock { _server = v.isEmpty ? defaultServerURL : v }
        UserDefaults.standard.set(serverURL, forKey: "server_url")
        notify(false)
    }

    func setTokens(access: String, refresh: String?) {
        lock.withLock { _access = access; if let refresh { _refresh = refresh }; _apiKey = nil }
        Keychain.set("access_token", access); Keychain.set("refresh_token", refreshToken); Keychain.set("api_key", nil)
        notify(false)
    }

    func setAPIKey(_ key: String) {
        lock.withLock { _apiKey = key; _access = nil; _refresh = nil }
        Keychain.set("api_key", key); Keychain.set("access_token", nil); Keychain.set("refresh_token", nil)
        notify(false)
    }

    func clear() {
        lock.withLock { _access = nil; _refresh = nil; _apiKey = nil }
        Keychain.set("access_token", nil); Keychain.set("refresh_token", nil); Keychain.set("api_key", nil)
        notify(false)
    }

    func signalExpired() {
        guard isSignedIn else { return }
        clear()
        notify(true)
    }

    private func notify(_ expired: Bool) {
        let cb = onChange
        Task { @MainActor in cb?(expired) }
    }
}
