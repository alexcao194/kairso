import Combine
import SwiftUI

/// Result of a fetch that reloads when its id changes or a realtime topic it depends on fires.
@MainActor
final class Query<T>: ObservableObject {
    @Published var data: T?
    @Published var error: Error?
    @Published var loading = false
    private var fetcher: (() async throws -> T)?

    init() {}

    func load(_ fetch: @escaping () async throws -> T) async {
        fetcher = fetch
        await reload()
    }

    func reload() async {
        guard let fetcher else { return }
        loading = true
        defer { loading = false }
        do {
            data = try await fetcher()
            error = nil
        } catch is CancellationError {
        } catch let e as URLError where e.code == .cancelled {
        } catch {
            self.error = error
        }
    }
}

/// A list fetched page by page (`page`/`limit`/`hasMore` envelopes).
@MainActor
final class Paged<T>: ObservableObject {
    @Published var items: [T] = []
    @Published var hasMore = false
    @Published var loading = false
    @Published var error: Error?
    private var page = 1
    private var fetcher: ((Int) async throws -> ([T], Bool))?

    init() {}

    func load(_ fetch: @escaping (Int) async throws -> ([T], Bool)) async {
        fetcher = fetch
        await reload()
    }

    func reload() async {
        guard let fetcher else { return }
        loading = true
        defer { loading = false }
        do {
            let (items, more) = try await fetcher(1)
            self.items = items; hasMore = more; page = 1; error = nil
        } catch is CancellationError {
        } catch { self.error = error }
    }

    func loadMore() async {
        guard let fetcher, hasMore, !loading else { return }
        loading = true
        defer { loading = false }
        do {
            let (items, more) = try await fetcher(page + 1)
            self.items += items; hasMore = more; page += 1
        } catch { self.error = error }
    }
}

private struct RealtimeReload: ViewModifier {
    @EnvironmentObject private var app: AppModel
    let topics: Set<Topic>
    let reload: () async -> Void
    func body(content: Content) -> some View {
        content.onReceive(app.realtime.invalidations) { hit in
            if !hit.isDisjoint(with: topics) { Task { await reload() } }
        }
    }
}

extension View {
    /// Load [q] when the view appears or [id] changes; reload when a topic fires.
    func query<T>(_ q: Query<T>, id: some Equatable = 0, topics: Set<Topic> = [], _ fetch: @escaping () async throws -> T) -> some View {
        task(id: id) { await q.load(fetch) }
            .modifier(RealtimeReload(topics: topics) { await q.reload() })
    }

    func paged<T>(_ q: Paged<T>, id: some Equatable = 0, topics: Set<Topic> = [], _ fetch: @escaping (Int) async throws -> ([T], Bool)) -> some View {
        task(id: id) { await q.load(fetch) }
            .modifier(RealtimeReload(topics: topics) { await q.reload() })
    }
}

/// Shows loading, error (with retry) or the data of a [Query].
struct QueryView<T, Content: View>: View {
    @ObservedObject var query: Query<T>
    @ViewBuilder let content: (T) -> Content

    var body: some View {
        if let data = query.data {
            content(data)
        } else if let error = query.error {
            ErrorStateView(error: error) { Task { await query.reload() } }
        } else {
            LoadingView()
        }
    }
}

/// Follow `page`/`hasMore` envelopes until done (like web/lib/query/paged.ts).
func fetchAll<T>(limit: Int = 200, maxPages: Int = 5, _ page: (Int, Int) async throws -> ([T], Bool)) async throws -> [T] {
    var out: [T] = []
    var p = 1
    while p <= maxPages {
        let (items, more) = try await page(p, limit)
        out += items
        if !more { break }
        p += 1
    }
    return out
}

extension KairsoAPI {
    func allMyTasks(_ ws: String, archived: Bool? = nil) async throws -> [TaskResponse] {
        try await fetchAll { p, l in let r = try await listMyTasks(workspaceId: ws, archived: archived, limit: l, page: p); return (r.items ?? [], r.hasMore ?? false) }
    }
    func allProjectTasks(_ ws: String, _ projectId: String, archived: Bool? = false, parentId: String? = nil) async throws -> [TaskResponse] {
        try await fetchAll { p, l in
            let r = try await listTasks(workspaceId: ws, projectId: projectId, archived: archived, parentId: parentId, limit: l, page: p)
            return (r.items ?? [], r.hasMore ?? false)
        }
    }
    func allProjects(_ ws: String) async throws -> [ProjectResponse] {
        try await fetchAll(limit: 100) { p, l in let r = try await listProjects(workspaceId: ws, limit: l, page: p); return (r.items ?? [], r.hasMore ?? false) }
    }
    func allModules(_ projectId: String) async throws -> [ModuleResponse] {
        try await fetchAll(limit: 100) { p, l in let r = try await listModules(projectId: projectId, limit: l, page: p); return (r.items ?? [], r.hasMore ?? false) }
    }
    func allMembers(_ ws: String) async throws -> [WorkspaceMemberResponse] {
        try await fetchAll { p, l in let r = try await listWorkspaceMembers(workspaceId: ws, limit: l, page: p); return (r.items ?? [], r.hasMore ?? false) }
    }
    func overviews(_ ws: String) async throws -> [ProjectOverviewResponse] {
        let ids = try await allProjects(ws).compactMap(\.id)
        if ids.isEmpty { return [] }
        return try await getProjectOverviews(workspaceId: ws, projectIds: ids.joined(separator: ",")).items ?? []
    }
}
