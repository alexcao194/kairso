import SwiftUI
import UIKit

/// Shows `AppModel.toast` in its own window above every sheet and alert. Drawn inside RootView it sat
/// under any open sheet, so a save that failed in a form showed nothing (or only after the sheet closed).
@MainActor
enum ToastPresenter {
    private static var window: UIWindow?

    static func attach(_ app: AppModel) {
        guard window == nil,
              let scene = UIApplication.shared.connectedScenes.compactMap({ $0 as? UIWindowScene }).first
        else { return }
        let host = UIHostingController(rootView: ToastLayer().environmentObject(app))
        host.view.backgroundColor = .clear
        let w = PassthroughWindow(windowScene: scene)
        w.rootViewController = host
        w.windowLevel = .alert + 1
        w.backgroundColor = .clear
        w.isHidden = false
        window = w
    }
}

/// Lets touches through everywhere except on the toast itself.
private final class PassthroughWindow: UIWindow {
    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        let hit = super.hitTest(point, with: event)
        return hit === rootViewController?.view ? nil : hit
    }
}

private struct ToastLayer: View {
    @EnvironmentObject private var app: AppModel

    var body: some View {
        ZStack(alignment: .bottom) {
            Color.clear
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
        .ignoresSafeArea(.keyboard)
        .animation(.default, value: app.toast)
        .preferredColorScheme(app.colorScheme)
    }
}
