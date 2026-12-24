import Foundation
import UIKit

/// A newer version on the App Store. iOS doesn't let an app install itself, so updating opens its page there.
struct AppUpdate: Equatable {
    let version: String
    let url: URL

    static var installed: String { Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "" }

    private struct Lookup: Decodable {
        struct App: Decodable { let version: String, trackId: Int, minimumOsVersion: String? }
        let results: [App]
    }

    /// The App Store's version when it is newer than this one and runs on this device.
    static func find() async throws -> AppUpdate? {
        guard let id = Bundle.main.bundleIdentifier,
              let url = URL(string: "https://itunes.apple.com/lookup?bundleId=\(id)") else { return nil }
        let (data, _) = try await URLSession.shared.data(for: URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData))
        guard let app = try JSONDecoder().decode(Lookup.self, from: data).results.first,
              isNewer(app.version, than: installed),
              !isNewer(app.minimumOsVersion ?? "0", than: await UIDevice.current.systemVersion),
              let page = URL(string: "https://apps.apple.com/app/id\(app.trackId)") else { return nil }
        return AppUpdate(version: app.version, url: page)
    }

    /// Compares dotted versions number by number ("2.10" is newer than "2.9", "2.8" equals "2.8.0").
    static func isNewer(_ a: String, than b: String) -> Bool {
        let x = a.split(separator: ".").map { Int($0) ?? 0 }, y = b.split(separator: ".").map { Int($0) ?? 0 }
        for i in 0..<max(x.count, y.count) {
            let l = i < x.count ? x[i] : 0, r = i < y.count ? y[i] : 0
            if l != r { return l > r }
        }
        return false
    }
}
