import FirebaseAnalytics
import FirebaseCore
import FirebaseCrashlytics
import Foundation

/// Crash reports (Crashlytics) and usage analytics (GA4 through Firebase Analytics).
///
/// Both need GoogleService-Info.plist; without it Firebase isn't configured and every call here is
/// a no-op. Only opaque IDs and event names are sent: no names, emails or task content.
enum Telemetry {
    private static var enabled: Bool { FirebaseApp.app() != nil }

    /// Call after FirebaseApp.configure().
    static func start() {
        guard enabled else { return }
        #if DEBUG
        // Debug builds don't send crashes, so development noise stays out of the dashboard.
        Crashlytics.crashlytics().setCrashlyticsCollectionEnabled(false)
        #else
        Crashlytics.crashlytics().setCrashlyticsCollectionEnabled(true)
        #endif
    }

    /// Logs a product event; `name` is snake_case.
    static func event(_ name: String, _ params: [String: String] = [:]) {
        guard enabled else { return }
        Analytics.logEvent(name, parameters: params.isEmpty ? nil : params)
    }

    /// Ties crashes and events to the signed-in user's opaque ID (nil when signed out).
    static func setUser(_ id: String?) {
        guard enabled else { return }
        Analytics.setUserID(id)
        Crashlytics.crashlytics().setUserID(id ?? "")
    }

    /// Records a handled error that still deserves attention.
    static func record(_ error: Error) {
        guard enabled else { return }
        Crashlytics.crashlytics().record(error: error)
    }
}
