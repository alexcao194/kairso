import Combine
import FirebaseMessaging
import Foundation
import Observation
import SwiftUI
import UserNotifications

/// Everything the app shares, created once at launch.
@MainActor
@Observable
final class AppModel {
    let credentials = Credentials()
    @ObservationIgnored let client: APIClient
    @ObservationIgnored let api: KairsoAPI
    @ObservationIgnored let auth: AuthService
    @ObservationIgnored let realtime: Realtime

    var isSignedIn: Bool
    var serverURL: String
    var workspaceId: String? {
        didSet {
            UserDefaults.standard.set(workspaceId, forKey: "workspace_id")
            realtime.workspaceId = workspaceId
        }
    }
    var themeMode: String { didSet { UserDefaults.standard.set(themeMode, forKey: "theme_mode") } }
    /// Short message shown at the bottom (errors, confirmations).
    var toast: String?
    /// Data of the push notification the app was opened from.
    var pendingPush: [String: String]?
    var pushToken: String?

    init() {
        client = APIClient(credentials: credentials)
        api = KairsoAPI(client: client)
        auth = AuthService(api: api, credentials: credentials)
        realtime = Realtime(credentials: credentials, connId: client.connId)
        isSignedIn = credentials.isSignedIn
        serverURL = credentials.serverURL
        workspaceId = UserDefaults.standard.string(forKey: "workspace_id")
        themeMode = UserDefaults.standard.string(forKey: "theme_mode") ?? "system"
        realtime.workspaceId = workspaceId
        credentials.onChange = { [weak self] expired in
            guard let self else { return }
            self.isSignedIn = self.credentials.isSignedIn
            self.serverURL = self.credentials.serverURL
            if !self.isSignedIn { self.workspaceId = nil }
            if expired { self.toast = L("session_expired") }
        }
    }

    var colorScheme: ColorScheme? { themeMode == "dark" ? .dark : themeMode == "light" ? .light : nil }

    /// Run a mutation; failures become a toast. Returns whether it succeeded.
    @discardableResult
    func run(success: String? = nil, _ block: @escaping () async throws -> Void) async -> Bool {
        do {
            try await block()
            if let success { toast = success }
            return true
        } catch is CancellationError {
            return false
        } catch {
            toast = describe(error)
            return false
        }
    }

    func describe(_ error: Error) -> String {
        if let e = error as? APIError, e.status == 403 { return L("common_permission_denied") }
        if (error as NSError).domain == NSURLErrorDomain { return L("common_offline") }
        return error.localizedDescription
    }

    // MARK: Push

    func requestPush() {
        guard AuthService.hasNativeConfig else { return }
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .badge, .sound]) { granted, _ in
            guard granted else { return }
            Task { @MainActor in UIApplication.shared.registerForRemoteNotifications() }
        }
    }

    func registerPushToken(_ token: String) {
        pushToken = token
        guard isSignedIn else { return }
        Task { try? await api.registerDevice(body: RegisterDeviceRequest(locale: Locale.current.language.languageCode?.identifier, platform: "ios", token: token)) }
    }

    func signOut() async {
        if let t = pushToken { try? await api.unregisterDevice(body: UnregisterDeviceRequest(token: t)) }
        realtime.stop()
        auth.signOut()
    }
}

/// Localized string by key, with `%@`/`%lld` arguments.
func L(_ key: String, _ args: CVarArg...) -> String {
    let format = NSLocalizedString(key, comment: "")
    return args.isEmpty ? format : String(format: format, locale: Locale.current, arguments: args)
}
