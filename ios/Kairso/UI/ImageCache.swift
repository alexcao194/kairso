import SwiftUI
import UIKit

/// App-wide image cache for avatars and logos. `AsyncImage` keeps nothing in memory, so
/// every row that scrolls into view downloaded the same avatar again. Here decoded images
/// stay in memory, responses go to a disk `URLCache`, and concurrent requests for one URL
/// share a single download.
final class ImageCache: @unchecked Sendable {
    static let shared = ImageCache()

    private let memory = NSCache<NSString, UIImage>()
    private let lock = NSLock()
    private var inFlight: [String: Task<UIImage?, Never>] = [:]
    private let session: URLSession = {
        let config = URLSessionConfiguration.default
        config.urlCache = URLCache(memoryCapacity: 8 << 20, diskCapacity: 150 << 20, directory: nil)
        config.requestCachePolicy = .returnCacheDataElseLoad
        return URLSession(configuration: config)
    }()

    private init() { memory.countLimit = 400 }

    /// Signed URLs change their query on every fetch; the object is the same, so key on the path.
    private func key(_ url: URL) -> String {
        guard let q = url.query, q.contains("Signature") || q.contains("X-Amz-") else { return url.absoluteString }
        var c = URLComponents(url: url, resolvingAgainstBaseURL: false)
        c?.query = nil
        return c?.string ?? url.absoluteString
    }

    func cached(_ url: URL) -> UIImage? { memory.object(forKey: key(url) as NSString) }

    func load(_ url: URL) async -> UIImage? {
        let k = key(url)
        if let hit = memory.object(forKey: k as NSString) { return hit }
        let task: Task<UIImage?, Never> = lock.withLock {
            if let running = inFlight[k] { return running }
            let session = self.session
            let t = Task.detached(priority: .utility) { () -> UIImage? in
                guard let (data, _) = try? await session.data(from: url), let img = UIImage(data: data) else { return nil }
                return img.preparingForDisplay() ?? img  // decode off the main thread
            }
            inFlight[k] = t
            return t
        }
        let image = await task.value
        lock.withLock { inFlight[k] = nil }
        if let image { memory.setObject(image, forKey: k as NSString) }
        return image
    }
}

/// Image from the shared cache: shows at once when already loaded, otherwise fades in.
struct CachedImage: View {
    let url: URL
    @State private var image: UIImage?

    init(url: URL) {
        self.url = url
        _image = State(initialValue: ImageCache.shared.cached(url))
    }

    var body: some View {
        ZStack {
            if let image {
                Image(uiImage: image).resizable().scaledToFill().transition(.opacity)
            } else {
                Color.clear
            }
        }
        .task(id: url) {
            if let hit = ImageCache.shared.cached(url) { image = hit; return }
            let loaded = await ImageCache.shared.load(url)
            withAnimation(.easeOut(duration: 0.15)) { image = loaded }
        }
    }
}
