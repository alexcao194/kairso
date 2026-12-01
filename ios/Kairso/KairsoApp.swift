import FirebaseCore
import FirebaseMessaging
import GoogleSignIn
import SwiftUI
import UserNotifications

final class AppDelegate: NSObject, UIApplicationDelegate, UNUserNotificationCenterDelegate, MessagingDelegate {
    var model: AppModel?

    func application(_ application: UIApplication, didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        AuthService.configureFirebase()
        Telemetry.start()
        UNUserNotificationCenter.current().delegate = self
        if AuthService.hasNativeConfig { Messaging.messaging().delegate = self }
        return true
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        Messaging.messaging().apnsToken = deviceToken
    }

    func messaging(_ messaging: Messaging, didReceiveRegistrationToken fcmToken: String?) {
        guard let fcmToken else { return }
        Task { @MainActor in self.model?.registerPushToken(fcmToken) }
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification) async -> UNNotificationPresentationOptions {
        await MainActor.run { model?.realtime.invalidate(.notifications) }
        return [.banner, .sound, .list]
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse) async {
        let info = response.notification.request.content.userInfo
        let data = info.reduce(into: [String: String]()) { out, kv in
            if let k = kv.key as? String, let v = kv.value as? String { out[k] = v }
        }
        await MainActor.run { model?.pendingPush = data }
    }
}

@main
struct KairsoApp: App {
    @UIApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @StateObject private var app = AppModel()

    var body: some Scene {
        WindowGroup {
            RootView()
                .environmentObject(app)
                .preferredColorScheme(app.colorScheme)
                .onAppear { delegate.model = app }
                .onOpenURL { GIDSignIn.sharedInstance.handle($0) }
        }
    }
}

/// Sign-in, then workspace choice, then the app.
struct RootView: View {
    @EnvironmentObject private var app: AppModel

    var body: some View {
        ZStack(alignment: .bottom) {
            Group {
                if !app.isSignedIn {
                    LoginView()
                } else if let ws = app.workspaceId {
                    MainShell(workspaceId: ws).id(ws)
                } else {
                    KNavStack { WorkspacePickerView(embedded: false) }
                }
            }
            if let t = app.toast {
                // A brief system-style banner (material background, adapts to light/dark).
                Text(t)
                    .font(.subheadline.weight(.medium)).multilineTextAlignment(.center)
                    .padding(.horizontal, 18).padding(.vertical, 12)
                    .background(.regularMaterial, in: Capsule())
                    .shadow(color: .black.opacity(0.12), radius: 12, y: 4)
                    .padding(.horizontal, 16).padding(.bottom, 90)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                    .task(id: t) {
                        try? await Task.sleep(nanoseconds: 3_000_000_000)
                        withAnimation { app.toast = nil }
                    }
                    .onTapGesture { app.toast = nil }
            }
        }
        .animation(.default, value: app.toast)
    }
}
