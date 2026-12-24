import SwiftUI

/// Yellow dot shown while a newer version is available.
struct UpdateDot: View {
    var body: some View {
        Circle().fill(Color.yellow).frame(width: 10, height: 10)
            .overlay(Circle().stroke(Color(.systemBackground), lineWidth: 1.5))
    }
}

/// "New version" row: a tap opens the App Store. Nothing when up to date.
struct UpdateRow: View {
    @EnvironmentObject private var app: AppModel
    @Environment(\.openURL) private var openURL

    var body: some View {
        if let u = app.update {
            Button { openURL(u.url) } label: {
                HStack(spacing: 12) {
                    IconTile(systemImage: "arrow.down.circle", hue: K.amber)
                    VStack(alignment: .leading) {
                        Text(L("update_available", u.version)).foregroundStyle(K.ink)
                        Text(L("update_app_store")).font(.caption).foregroundStyle(K.inkFaint)
                    }
                    Spacer()
                    UpdateDot().accessibilityHidden(true)
                }
            }
        }
    }
}
