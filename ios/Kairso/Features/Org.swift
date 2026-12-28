import SwiftUI

// MARK: Custom roles (shared with the member list)

/// One of the nine UI hues by name (`blue`, `violet`…), or nil for the default colour.
func hueNamed(_ name: String?) -> Hue? {
    switch name {
    case "blue": return K.blue; case "violet": return K.violet; case "pink": return K.pink; case "rose": return K.rose
    case "orange": return K.orange; case "amber": return K.amber; case "green": return K.green; case "teal": return K.teal
    case "cyan": return K.cyan
    default: return nil
    }
}

private var accentHue: Hue { Hue(ink: K.accent, soft: K.accentSoft, line: K.accent, vivid: K.accent) }

/// userId → custom roles they hold, in role order (web: rolesByMember).
func rolesByMember(_ roles: [RoleResponse]?) -> [String: [RoleResponse]] {
    var out: [String: [RoleResponse]] = [:]
    for r in (roles ?? []).sorted(by: { ($0.position ?? 0) < ($1.position ?? 0) }) {
        for uid in r.memberIds ?? [] { out[uid, default: []].append(r) }
    }
    return out
}

struct RoleChip: View {
    let role: RoleResponse
    var body: some View { Pill(text: role.name ?? "", hue: hueNamed(role.color) ?? accentHue, dot: true) }
}

/// Chips for the custom roles a member holds; `max` folds the rest into “+n”.
struct RoleChips: View {
    let held: [RoleResponse]
    var max = 3
    var body: some View {
        if !held.isEmpty {
            HStack(spacing: 4) {
                ForEach(Array(held.prefix(max)), id: \.self) { RoleChip(role: $0) }
                if held.count > max { Text("+\(held.count - max)").font(.caption2).foregroundStyle(K.inkFaint) }
            }
        }
    }
}

// MARK: Screen

extension OrgNodeResponse: Identifiable {}

/// “Tổ chức”: the org chart and the office map, read-first (editing stays on the web).
struct OrgView: View {
    @State var initialTab: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var members = Query<[WorkspaceMemberResponse]>()
    @StateObject private var roles = Query<[RoleResponse]>()
    @StateObject private var office = Query<OfficeResponse>()
    @State private var floorId: String?
    @State private var focusUser: String?

    var body: some View {
        let byUser = Dictionary((members.data ?? []).compactMap { m in m.userId.map { ($0, m) } }, uniquingKeysWith: { a, _ in a })
        let held = rolesByMember(roles.data)
        VStack(spacing: 0) {
            Picker("", selection: $initialTab) {
                Text(L("org_tab_chart")).tag("chart")
                Text(L("org_tab_office")).tag("office")
            }
            .pickerStyle(.segmented).padding(12)
            Group {
                if initialTab == "office" {
                    OfficeTab(office: office, byUser: byUser, held: held, floorId: $floorId, focusUser: $focusUser)
                } else {
                    ChartTab(byUser: byUser, held: held, office: office.data) { seat in
                        floorId = seat.floorId; focusUser = seat.userId; initialTab = "office"
                    }
                }
            }
            .frame(maxHeight: .infinity)
        }
        .background(K.bg)
        .navigationTitle(L("nav_org"))
        .navigationBarTitleDisplayMode(.inline)
        .query(members, id: ws.id, topics: [.members]) { try await app.api.allMembers(ws.id).filter { $0.status?.rawValue != "pending" } }
        .query(roles, id: ws.id, topics: [.roles, .members]) { try await app.api.listCustomRoles(workspaceId: ws.id) }
        .query(office, id: ws.id, topics: [.office]) { try await app.api.getTheOfficeMap(workspaceId: ws.id) }
    }
}

private func floorLabel(_ office: OfficeResponse?, _ floorId: String?) -> String? {
    guard let f = office?.floors?.first(where: { $0.id == floorId }) else { return nil }
    let b = office?.buildings?.first { $0.id == f.buildingId }
    return [b?.name, f.name].compactMap { $0 }.joined(separator: " · ")
}

// MARK: Org chart

private struct OrgTree {
    let byId: [String: OrgNodeResponse]
    private let children: [String: [OrgNodeResponse]]
    private static let root = "\u{0}root"

    init(_ nodes: [OrgNodeResponse]) {
        var ids: [String: OrgNodeResponse] = [:]
        for n in nodes { if let id = n.id { ids[id] = n } }
        byId = ids
        var kids: [String: [OrgNodeResponse]] = [:]
        for n in nodes {
            let p = n.parentId.flatMap { ids[$0] != nil ? $0 : nil } ?? OrgTree.root
            kids[p, default: []].append(n)
        }
        children = kids.mapValues { $0.sorted { ($0.position ?? 0) < ($1.position ?? 0) } }
    }

    func kids(_ id: String?) -> [OrgNodeResponse] { children[id ?? OrgTree.root] ?? [] }

    func people(_ id: String) -> Int {
        kids(id).reduce(0) { $0 + ($1.kind == "person" ? 1 : 0) + people($1.id ?? "") }
    }

    /// Unit names above `id`, root first.
    func path(_ id: String) -> [String] {
        var out: [String] = []
        var cur = byId[id]?.parentId
        var guardCount = 0
        while let c = cur, let n = byId[c], guardCount < 64 {
            if n.kind == "unit" { out.insert(n.name ?? "", at: 0) }
            cur = n.parentId
            guardCount += 1
        }
        return out
    }
}

private struct ChartRow: Identifiable {
    let node: OrgNodeResponse
    let depth: Int
    let hasKids: Bool
    var id: String { node.id ?? "" }
}

private struct ChartTab: View {
    let byUser: [String: WorkspaceMemberResponse]
    let held: [String: [RoleResponse]]
    let office: OfficeResponse?
    let onShowSeat: (SeatResponse) -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var chart = Query<OrgChartResponse>()
    @State private var search = ""
    @State private var collapsed: Set<String> = []
    @State private var open: OrgNodeResponse?

    private func name(_ n: OrgNodeResponse) -> String {
        n.kind == "person" ? (byUser[n.userId ?? ""]?.userName ?? n.name ?? "") : (n.name ?? "")
    }

    private func rows(_ nodes: [OrgNodeResponse], _ tree: OrgTree) -> [ChartRow] {
        let q = search.trimmingCharacters(in: .whitespaces).lowercased()
        if !q.isEmpty {
            return nodes.filter { n in
                // A person matches by name, alias or the name of a role they hold; a unit by name or subtitle.
                name(n).lowercased().contains(q)
                    || (n.kind == "unit" && (n.title ?? "").lowercased().contains(q))
                    || (byUser[n.userId ?? ""]?.userAlias ?? "").lowercased().contains(q)
                    || (held[n.userId ?? ""] ?? []).contains { ($0.name ?? "").lowercased().contains(q) }
            }.map { ChartRow(node: $0, depth: 0, hasKids: false) }
        }
        var out: [ChartRow] = []
        func walk(_ parent: String?, _ depth: Int) {
            for n in tree.kids(parent) {
                let id = n.id ?? ""
                let has = !tree.kids(id).isEmpty
                out.append(ChartRow(node: n, depth: depth, hasKids: has))
                if has && !collapsed.contains(id) { walk(id, depth + 1) }
            }
        }
        walk(nil, 0)
        return out
    }

    private func toggle(_ id: String) {
        if collapsed.contains(id) { collapsed.remove(id) } else { collapsed.insert(id) }
    }

    var body: some View {
        QueryView(query: chart) { data in
            let nodes = data.nodes ?? []
            let tree = OrgTree(nodes)
            List {
                if nodes.isEmpty {
                    EmptyStateView(text: L("org_empty_chart"), systemImage: "person.3")
                }
                ForEach(rows(nodes, tree)) { row in
                    let n = row.node
                    let id = n.id ?? ""
                    ChartNodeRow(
                        node: n, depth: row.depth, name: name(n), member: byUser[n.userId ?? ""], roles: held[n.userId ?? ""] ?? [],
                        people: n.kind == "unit" ? tree.people(id) : 0, reports: tree.kids(id).count,
                        signers: !ws.kpiOn ? [] : [
                            byUser[n.kpiControllerId ?? ""]?.userName.map { L("org_kpi_controller", $0) },
                            byUser[n.kpiApproverId ?? ""]?.userName.map { L("org_kpi_approver", $0) },
                        ].compactMap { $0 },
                        path: search.isEmpty ? nil : tree.path(id).joined(separator: " › "),
                        expanded: row.hasKids ? !collapsed.contains(id) : nil,
                        onToggle: { toggle(id) }
                    )
                    .contentShape(Rectangle())
                    .onTapGesture { if n.kind == "person" { open = n } else if row.hasKids { toggle(id) } }
                    .listRowSeparator(.hidden)
                    .listRowInsets(EdgeInsets(top: 3, leading: 8, bottom: 3, trailing: 16))
                }
                if !nodes.isEmpty && ws.can("org.manage") {
                    Text(L("org_edit_on_web")).font(.caption).foregroundStyle(K.inkFaint).listRowSeparator(.hidden)
                }
            }
            .listStyle(.plain)
            .searchable(text: $search, placement: .navigationBarDrawer(displayMode: .always), prompt: L("org_search"))
        }
        .query(chart, id: ws.id, topics: [.orgChart]) { try await app.api.getTheOrgChart(workspaceId: ws.id) }
        .sheet(item: $open) { n in
            let m = byUser[n.userId ?? ""]
            let seat = office?.seats?.first { $0.userId == n.userId }
            PersonSheet(
                name: m?.userName ?? n.name ?? "", alias: m?.userAlias, avatar: m?.userAvatar, seed: n.userId,
                title: n.title, path: OrgTree(chart.data?.nodes ?? []).path(n.id ?? "").joined(separator: " › "),
                roles: held[n.userId ?? ""] ?? [], seat: seat.flatMap { floorLabel(office, $0.floorId) },
                onShowSeat: seat.map { s in { open = nil; onShowSeat(s) } }
            )
        }
    }
}

private struct ChartNodeRow: View {
    let node: OrgNodeResponse
    let depth: Int
    let name: String
    let member: WorkspaceMemberResponse?
    let roles: [RoleResponse]
    let people: Int
    let reports: Int
    let signers: [String]
    let path: String?
    let expanded: Bool?
    let onToggle: () -> Void

    var body: some View {
        let hue = hueNamed(node.color)
        let unit = node.kind == "unit"
        HStack(spacing: 4) {
            Button(action: onToggle) {
                Image(systemName: expanded == true ? "chevron.down" : "chevron.right")
                    .font(.caption.weight(.semibold)).foregroundStyle(K.inkFaint)
                    .frame(width: 28, height: 28)
                    .opacity(expanded == nil ? 0 : 1)
            }
            .buttonStyle(.plain)
            .disabled(expanded == nil)
            .accessibilityLabel(L(expanded == true ? "org_collapse" : "org_expand"))
            HStack(spacing: 10) {
                if unit {
                    RoundedRectangle(cornerRadius: 9).fill(hue?.vivid ?? K.accent).frame(width: 34, height: 34)
                        .overlay(Image(systemName: "person.3.fill").font(.caption).foregroundStyle(.white))
                } else {
                    AvatarView(name: name, url: member?.userAvatar, size: 34, seed: node.userId, profileId: node.userId)
                }
                VStack(alignment: .leading, spacing: 2) {
                    Text(name).font(.body.weight(unit ? .semibold : .medium)).foregroundStyle(unit ? (hue?.ink ?? K.ink) : K.ink).lineLimit(1)
                    let sub = [
                        unit ? node.title.flatMap { $0.isEmpty ? nil : $0 } : nil,
                        unit && people > 0 ? L("org_people", people) : nil,
                        !unit && reports > 0 ? L("org_reports", reports) : nil,
                        path.flatMap { $0.isEmpty ? nil : $0 },
                    ].compactMap { $0 }.joined(separator: " · ")
                    if !sub.isEmpty { Text(sub).font(.caption).foregroundStyle(K.inkFaint).lineLimit(2) }
                    ForEach(signers, id: \.self) { Text($0).font(.caption).foregroundStyle(K.inkFaint).lineLimit(1) }
                    if !unit && !roles.isEmpty { RoleChips(held: roles).padding(.top, 2) }
                }
                Spacer(minLength: 0)
            }
            .padding(.horizontal, 10).padding(.vertical, 8)
            .background(unit ? (hue?.soft ?? K.surface) : K.surface, in: RoundedRectangle(cornerRadius: 12))
            .overlay(RoundedRectangle(cornerRadius: 12).stroke(hue?.line ?? K.border, lineWidth: 1))
        }
        .padding(.leading, CGFloat(18 * min(depth, 6)))
    }
}

private struct PersonSheet<Actions: View>: View {
    let name: String
    let alias: String?
    let avatar: String?
    let seed: String?
    let title: String?
    let path: String?
    let roles: [RoleResponse]
    let seat: String?
    var onShowSeat: (() -> Void)?
    @ViewBuilder var actions: () -> Actions
    @EnvironmentObject private var router: Router
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        KNavStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    HStack(spacing: 14) {
                        AvatarView(name: name, url: avatar, size: 52, seed: seed)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(name).font(.title3.weight(.semibold)).foregroundStyle(K.ink).lineLimit(1)
                            let sub = [alias.map { "@\($0)" }, title.flatMap { $0.isEmpty ? nil : $0 }].compactMap { $0 }.joined(separator: " · ")
                            if !sub.isEmpty { Text(sub).font(.subheadline).foregroundStyle(K.inkFaint) }
                        }
                    }
                    if let path, !path.isEmpty { Text(path).font(.subheadline).foregroundStyle(K.inkMuted) }
                    if !roles.isEmpty {
                        ScrollView(.horizontal, showsIndicators: false) { RoleChips(held: roles, max: 20) }
                    }
                    if let seat {
                        HStack {
                            Image(systemName: "chair").foregroundStyle(K.inkFaint)
                            Text(seat).font(.subheadline).foregroundStyle(K.ink)
                            Spacer()
                            if let onShowSeat { Button(L("org_tab_office"), action: onShowSeat) }
                        }
                    }
                    if let seed, !seed.isEmpty {
                        Button { dismiss(); router.go(.profile(seed)) } label: {
                            Label(L("profile_view_of", name), systemImage: "person.crop.circle").frame(maxWidth: .infinity)
                        }
                        .secondaryAction()
                    }
                    actions()
                }
                .padding(20)
            }
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button(L("common_close")) { dismiss() } } }
        }
        .kDetents(.medium, .large)
    }
}

extension PersonSheet where Actions == EmptyView {
    init(name: String, alias: String?, avatar: String?, seed: String?, title: String?, path: String?, roles: [RoleResponse], seat: String?, onShowSeat: (() -> Void)?) {
        self.init(name: name, alias: alias, avatar: avatar, seed: seed, title: title, path: path, roles: roles, seat: seat, onShowSeat: onShowSeat) { EmptyView() }
    }
}

// MARK: Office map

private struct OfficeTab: View {
    @ObservedObject var office: Query<OfficeResponse>
    let byUser: [String: WorkspaceMemberResponse]
    let held: [String: [RoleResponse]]
    @Binding var floorId: String?
    @Binding var focusUser: String?
    @EnvironmentObject private var ws: WorkspaceContext

    var body: some View {
        QueryView(query: office) { o in
            let buildings = (o.buildings ?? []).sorted { ($0.position ?? 0) < ($1.position ?? 0) }
            let floors = buildings.flatMap { b in (o.floors ?? []).filter { $0.buildingId == b.id }.sorted { ($0.position ?? 0) < ($1.position ?? 0) } }
            if floors.isEmpty {
                EmptyStateView(text: L(buildings.isEmpty ? "org_empty_office" : "org_empty_building"), systemImage: "building.2")
                    .frame(maxHeight: .infinity, alignment: .top)
            } else {
                let mine = o.seats?.first { $0.userId == ws.me?.id }
                let current = floors.first { $0.id == floorId } ?? floors.first { $0.id == mine?.floorId } ?? floors[0]
                VStack(spacing: 0) {
                    if buildings.count > 1 {
                        ChipRow(options: buildings.compactMap(\.id), selected: Binding(get: { current.buildingId ?? "" }, set: { b in
                            floorId = floors.first { $0.buildingId == b }?.id
                        })) { id in buildings.first { $0.id == id }?.name ?? "" }
                    }
                    let inBuilding = floors.filter { $0.buildingId == current.buildingId }
                    ChipRow(options: inBuilding.compactMap(\.id), selected: Binding(get: { current.id ?? "" }, set: { floorId = $0 })) { id in
                        inBuilding.first { $0.id == id }?.name ?? ""
                    }
                    FloorView(floorId: current.id ?? "", office: o, byUser: byUser, held: held, mine: mine, focusUser: $focusUser) { floorId = $0 }
                        .id(current.id)
                }
            }
        }
    }
}

private enum FloorTap: Identifiable {
    case chair(LayoutItem)
    case seat(SeatResponse)
    var id: String {
        switch self {
        case .chair(let it): return "c" + (it.id ?? "")
        case .seat(let s): return "s" + (s.userId ?? "")
        }
    }
}

/// Draw order: floor-level areas first, then furniture, chairs, labels on top (web: layerOf).
private let layers: [String: Int] = ["zone": 0, "room": 1, "restroom": 1, "kitchen": 1, "wall": 3, "window": 4, "door": 4, "column": 4, "chair": 6, "label": 8]
private func layerOf(_ it: LayoutItem) -> Int { (layers[it.type ?? ""] ?? 5) * 1000 + (it.z ?? 0) }
private let avatarUnits: CGFloat = 44

private struct FloorView: View {
    let floorId: String
    let office: OfficeResponse
    let byUser: [String: WorkspaceMemberResponse]
    let held: [String: [RoleResponse]]
    let mine: SeatResponse?
    @Binding var focusUser: String?
    let onFloor: (String?) -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var floor = Query<FloorDetailResponse>()
    @State private var tap: FloorTap?

    var body: some View {
        VStack(spacing: 0) {
            Group {
                if let f = floor.data, f.id == floorId {
                    FloorCanvas(floor: f, byUser: byUser, meId: ws.me?.id, focusUser: $focusUser) { tap = $0 }
                } else if let e = floor.error {
                    ErrorStateView(error: e) { Task { await floor.reload() } }
                } else {
                    LoadingView()
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            Divider()
            HStack(spacing: 8) {
                RoundedRectangle(cornerRadius: 3).fill(K.green.soft).frame(width: 12, height: 12)
                    .overlay(RoundedRectangle(cornerRadius: 3).stroke(K.green.line))
                Text(L("org_free_chair")).font(.caption).foregroundStyle(K.inkMuted)
                Text(status).font(.caption).foregroundStyle(K.inkFaint).lineLimit(2)
                Spacer(minLength: 0)
                if let mine {
                    Button(L("org_find_me")) { onFloor(mine.floorId); focusUser = mine.userId }.font(.caption.weight(.semibold))
                }
            }
            .padding(.horizontal, 16).padding(.vertical, 10)
        }
        .query(floor, id: floorId, topics: [.office]) { try await app.api.getAFloor(workspaceId: ws.id, floorId: floorId) }
        .sheet(item: $tap) { t in
            switch t {
            case .chair(let item): chairSheet(item)
            case .seat(let s): seatSheet(s)
            }
        }
    }

    private var status: String {
        guard let mine else { return L("org_no_seat") }
        if mine.floorId == floorId { return L("org_your_seat") }
        return L("org_seated_elsewhere", floorLabel(office, mine.floorId) ?? "")
    }

    private func afterSeat() async {
        await floor.reload()
        app.realtime.invalidate(.office)
    }

    private func chairSheet(_ item: LayoutItem) -> some View {
        KNavStack {
            VStack(alignment: .leading, spacing: 12) {
                Text(item.label.flatMap { $0.isEmpty ? nil : $0 } ?? L("org_free_chair")).font(.headline)
                Text(floorLabel(office, floorId) ?? "").font(.subheadline).foregroundStyle(K.inkFaint)
                Button {
                    guard let me = ws.me?.id else { return }
                    Task {
                        let ok = await app.run(success: L("org_seat_saved"), errorMessage: { e in (e as? APIError)?.status == 409 ? L("org_seat_taken") : nil }) {
                            _ = try await app.api.seatAMember(workspaceId: ws.id, userId: me, body: SetSeatRequest(floorId: floorId, itemId: item.id, x: item.x, y: item.y))
                        }
                        if ok { tap = nil }
                        await afterSeat()
                    }
                } label: {
                    Text(L(mine == nil ? "org_sit_here" : "org_move_here")).frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.large)
                Spacer()
            }
            .padding(20)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button(L("common_close")) { tap = nil } } }
        }
        .kDetents(.medium)
    }

    private func seatSheet(_ s: SeatResponse) -> some View {
        let m = byUser[s.userId ?? ""]
        let isMe = s.userId == ws.me?.id
        return PersonSheet(
            name: m?.userName ?? m?.userAlias ?? "", alias: m?.userAlias, avatar: m?.userAvatar, seed: s.userId,
            title: isMe ? L("org_your_seat") : nil, path: floorLabel(office, s.floorId),
            roles: held[s.userId ?? ""] ?? [], seat: nil, onShowSeat: nil
        ) {
            if isMe {
                Button(role: .destructive) {
                    guard let me = ws.me?.id else { return }
                    Task {
                        await app.run(success: L("org_seat_removed")) { try await app.api.unseatAMember(workspaceId: ws.id, userId: me) }
                        tap = nil
                        await afterSeat()
                    }
                } label: {
                    Text(L("org_unseat")).frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered)
                .controlSize(.large)
            }
        }
    }
}

private enum ChairState { case free, mine, taken }

/// The floor plan, pannable and zoomable; tap a free chair or a person.
private struct FloorCanvas: View {
    let floor: FloorDetailResponse
    let byUser: [String: WorkspaceMemberResponse]
    let meId: String?
    @Binding var focusUser: String?
    let onTap: (FloorTap) -> Void

    @State private var scale: CGFloat = 1
    @State private var offset: CGPoint?
    @GestureState private var drag: CGSize = .zero
    @GestureState private var pinch: CGFloat = 1

    private var fw: CGFloat { CGFloat(max(floor.width ?? 1000, 1)) }
    private var fh: CGFloat { CGFloat(max(floor.height ?? 800, 1)) }

    var body: some View {
        GeometryReader { geo in
            let size = geo.size
            let fit = max(min((size.width - 24) / fw, (size.height - 24) / fh), 0.01)
            let base = CGPoint(x: (size.width - fw * fit) / 2, y: (size.height - fh * fit) / 2)
            let maxScale = max(4, 72 / (52 * fit))
            let s = min(max(scale * pinch, 0.6), maxScale)
            let center = CGPoint(x: size.width / 2, y: size.height / 2)
            let o0 = offset ?? base
            let k = s / scale
            let off = CGPoint(x: center.x - (center.x - o0.x) * k + drag.width, y: center.y - (center.y - o0.y) * k + drag.height)
            let items = (floor.layout ?? []).sorted { layerOf($0) < layerOf($1) }
            let seats = floor.seats ?? []
            let occupied = Dictionary(seats.compactMap { s in s.itemId.map { ($0, s) } }, uniquingKeysWith: { a, _ in a })
            let unit = fit * s

            ZStack(alignment: .topLeading) {
                Canvas { ctx, _ in
                    ctx.translateBy(x: off.x, y: off.y)
                    ctx.scaleBy(x: unit, y: unit)
                    let rect = CGRect(x: 0, y: 0, width: fw, height: fh)
                    ctx.fill(Path(rect), with: .color(K.surface))
                    ctx.stroke(Path(rect), with: .color(K.borderStrong), lineWidth: 3)
                    for it in items {
                        var state: ChairState?
                        if it.type == "chair" {
                            if let s = occupied[it.id ?? ""] { state = s.userId == meId ? .mine : .taken } else { state = .free }
                        }
                        drawItem(ctx, it, state)
                    }
                }
                ForEach(seats, id: \.self) { seat in
                    let m = byUser[seat.userId ?? ""]
                    let d = avatarUnits * unit
                    AvatarView(name: m?.userName ?? m?.userAlias, url: m?.userAvatar, size: d, seed: seat.userId)
                        .overlay(Circle().stroke(seat.userId == meId ? K.accent : Color.white, lineWidth: seat.userId == meId ? 2 : 1))
                        .position(x: off.x + CGFloat(seat.x ?? 0) * unit, y: off.y + CGFloat(seat.y ?? 0) * unit)
                        .allowsHitTesting(false)
                }
            }
            .frame(width: size.width, height: size.height)
            .clipped()
            .background(Color(.systemBackground))
            .contentShape(Rectangle())
            .gesture(
                DragGesture(minimumDistance: 0)
                    .updating($drag) { v, st, _ in st = v.translation }
                    .onEnded { v in
                        if hypot(v.translation.width, v.translation.height) < 8 {
                            handleTap(v.location, off: off, unit: unit, items: items, seats: seats, occupied: occupied)
                        } else {
                            offset = CGPoint(x: o0.x + v.translation.width, y: o0.y + v.translation.height)
                        }
                    }
                    .simultaneously(with:
                        MagnificationGesture()
                            .updating($pinch) { v, st, _ in st = v }
                            .onEnded { v in
                                let next = min(max(scale * v, 0.6), maxScale)
                                let r = next / scale
                                offset = CGPoint(x: center.x - (center.x - o0.x) * r, y: center.y - (center.y - o0.y) * r)
                                scale = next
                            }
                    )
            )
            .onAppear { focus(size: size, fit: fit, maxScale: maxScale) }
            .onValueChange(of: focusUser) { _ in focus(size: size, fit: fit, maxScale: maxScale) }
        }
    }

    /// "My seat" / "show on map": zoom to the person.
    private func focus(size: CGSize, fit: CGFloat, maxScale: CGFloat) {
        guard let uid = focusUser, let s = floor.seats?.first(where: { $0.userId == uid }) else { return }
        let target = min(maxScale, max(2.5, scale))
        scale = target
        offset = CGPoint(x: size.width / 2 - CGFloat(s.x ?? 0) * fit * target, y: size.height / 2 - CGFloat(s.y ?? 0) * fit * target)
        focusUser = nil
    }

    private func handleTap(_ p: CGPoint, off: CGPoint, unit: CGFloat, items: [LayoutItem], seats: [SeatResponse], occupied: [String: SeatResponse]) {
        let ux = (p.x - off.x) / unit, uy = (p.y - off.y) / unit
        let tol = 14 / unit
        if let seat = seats.min(by: { dist($0, ux, uy) < dist($1, ux, uy) }), dist(seat, ux, uy) <= avatarUnits / 2 + tol {
            onTap(.seat(seat)); return
        }
        if let chair = items.last(where: { $0.type == "chair" && occupied[$0.id ?? ""] == nil && hit($0, ux, uy, tol) }) {
            onTap(.chair(chair))
        }
    }

    private func dist(_ s: SeatResponse, _ x: CGFloat, _ y: CGFloat) -> CGFloat { hypot(CGFloat(s.x ?? 0) - x, CGFloat(s.y ?? 0) - y) }

    private func hit(_ it: LayoutItem, _ ux: CGFloat, _ uy: CGFloat, _ tol: CGFloat) -> Bool {
        let dx = ux - CGFloat(it.x ?? 0), dy = uy - CGFloat(it.y ?? 0)
        let r = -CGFloat(it.rotation ?? 0) * .pi / 180
        let lx = dx * cos(r) - dy * sin(r), ly = dx * sin(r) + dy * cos(r)
        return abs(lx) <= CGFloat(it.w ?? 0) / 2 + tol && abs(ly) <= CGFloat(it.h ?? 0) / 2 + tol
    }

    /// One layout item, in floor units (a simplified port of web/components/org/office/catalog.tsx).
    private func drawItem(_ base: GraphicsContext, _ it: LayoutItem, _ chair: ChairState?) {
        let w = CGFloat(it.w ?? 0), h = CGFloat(it.h ?? 0)
        guard w > 0, h > 0 else { return }
        var c = base
        c.translateBy(x: CGFloat(it.x ?? 0), y: CGFloat(it.y ?? 0))
        c.rotate(by: .degrees(it.rotation ?? 0))
        let hue = hueNamed(it.color)
        let fill = hue?.soft ?? K.surface
        let stroke = hue?.line ?? K.borderStrong
        let vivid = hue?.vivid ?? K.inkFaint
        let r = CGRect(x: -w / 2, y: -h / 2, width: w, height: h)
        func box(_ f: Color, _ s: Color, _ radius: CGFloat = 4, _ lw: CGFloat = 1.5) {
            let p = Path(roundedRect: r, cornerRadius: radius)
            c.fill(p, with: .color(f)); c.stroke(p, with: .color(s), lineWidth: lw)
        }
        // Rooms and zones may have corners of their own instead of the box.
        let corners = (it.points ?? []).map { CGPoint(x: $0.x ?? 0, y: $0.y ?? 0) }
        func area(_ radius: CGFloat) -> Path {
            guard corners.count > 2 else { return Path(roundedRect: r, cornerRadius: radius) }
            var p = Path()
            p.addLines(corners)
            p.closeSubpath()
            return p
        }
        func lines(_ width: CGFloat, _ color: Color, _ pairs: [(CGPoint, CGPoint)]) {
            var p = Path()
            for (a, b) in pairs { p.move(to: a); p.addLine(to: b) }
            c.stroke(p, with: .color(color), lineWidth: width)
        }
        func at(_ fx: CGFloat, _ fy: CGFloat) -> CGPoint { CGPoint(x: r.minX + w * fx, y: r.minY + h * fy) }
        switch it.type ?? "" {
        case "wall": c.fill(Path(r), with: .color(hue != nil ? vivid : K.inkMuted))
        case "room":
            let p = area(2)
            c.fill(p, with: .color((hue?.soft ?? K.surfaceSunken).opacity(0.55)))
            c.stroke(p, with: .color(hue?.line ?? K.inkFaint), lineWidth: 4)
        case "zone":
            let p = area(10)
            c.fill(p, with: .color(hue?.soft ?? K.accentSoft))
            c.stroke(p, with: .color(hue?.line ?? K.accent.opacity(0.5)), style: StrokeStyle(lineWidth: 2, dash: [10, 6]))
        case "door":
            var leaf = Path(); leaf.move(to: CGPoint(x: r.minX, y: r.minY)); leaf.addLine(to: CGPoint(x: r.minX, y: r.maxY))
            c.stroke(leaf, with: .color(K.inkMuted), lineWidth: 2.5)
            var arc = Path()
            arc.move(to: CGPoint(x: r.maxX, y: r.minY))
            arc.addQuadCurve(to: CGPoint(x: r.minX, y: r.maxY), control: CGPoint(x: r.maxX, y: r.maxY))
            c.stroke(arc, with: .color(K.inkFaint), style: StrokeStyle(lineWidth: 1.5, dash: [4, 4]))
        case "window":
            c.fill(Path(r), with: .color(K.blue.soft)); c.stroke(Path(r), with: .color(K.blue.line), lineWidth: 1.5)
        case "column": c.fill(Path(r), with: .color(K.inkFaint))
        case "stairs":
            box(fill, K.borderStrong, 0)
            let steps = max(3, Int(h / 24))
            var lines = Path()
            for i in 1..<steps { let y = r.minY + CGFloat(i) * h / CGFloat(steps); lines.move(to: CGPoint(x: r.minX, y: y)); lines.addLine(to: CGPoint(x: r.maxX, y: y)) }
            c.stroke(lines, with: .color(K.borderStrong), lineWidth: 1)
        case "elevator":
            box(fill, K.borderStrong, 0)
            var x = Path(); x.move(to: CGPoint(x: r.minX, y: r.minY)); x.addLine(to: CGPoint(x: r.maxX, y: r.maxY))
            x.move(to: CGPoint(x: r.maxX, y: r.minY)); x.addLine(to: CGPoint(x: r.minX, y: r.maxY))
            c.stroke(x, with: .color(K.borderStrong), lineWidth: 1.5)
        case "desk":
            box(fill, stroke)
            let bw = min(w * 0.6, 60)
            c.fill(Path(roundedRect: CGRect(x: -bw / 2, y: r.minY + 6, width: bw, height: 6), cornerRadius: 2), with: .color(vivid))
        case "desk_l":
            let d = min(w, h) * 0.42
            var p = Path()
            p.move(to: CGPoint(x: r.minX, y: r.minY)); p.addLine(to: CGPoint(x: r.maxX, y: r.minY)); p.addLine(to: CGPoint(x: r.maxX, y: r.minY + d))
            p.addLine(to: CGPoint(x: r.minX + d, y: r.minY + d)); p.addLine(to: CGPoint(x: r.minX + d, y: r.maxY)); p.addLine(to: CGPoint(x: r.minX, y: r.maxY)); p.closeSubpath()
            c.fill(p, with: .color(fill)); c.stroke(p, with: .color(stroke), lineWidth: 1.5)
        case "table_rect": box(fill, stroke, min(w, h) * 0.18)
        case "table_round", "plant":
            let plant = it.type == "plant"
            let p = Path(ellipseIn: r)
            c.fill(p, with: .color(plant ? (hue?.soft ?? K.green.soft) : fill))
            c.stroke(p, with: .color(plant ? (hue?.line ?? K.green.line) : stroke), lineWidth: 1.5)
        case "chair":
            let (cf, cs): (Color, Color) = chair == .free ? (K.green.soft, K.green.line) : chair == .mine ? (K.accentSoft, K.accent) : (fill, stroke)
            let seat = Path(roundedRect: CGRect(x: r.minX + w * 0.08, y: r.minY + h * 0.18, width: w * 0.84, height: h * 0.76), cornerRadius: w * 0.18)
            c.fill(seat, with: .color(cf)); c.stroke(seat, with: .color(cs), lineWidth: chair == .free ? 2.5 : 1.5)
            c.fill(Path(roundedRect: CGRect(x: r.minX + w * 0.12, y: r.minY, width: w * 0.76, height: h * 0.2), cornerRadius: h * 0.08),
                   with: .color(chair == .free ? K.green.vivid : hue != nil ? vivid : K.borderStrong))
        case "locker":
            box(fill, stroke, 2)
            let doors = max(2, Int((w / 40).rounded()))
            lines(1, stroke, (1..<doors).map { i in (at(CGFloat(i) / CGFloat(doors), 0), at(CGFloat(i) / CGFloat(doors), 1)) })
        case "bed":
            box(fill, stroke, 6)
            let pillow = Path(roundedRect: CGRect(x: r.minX + w * 0.14, y: r.minY + h * 0.05, width: w * 0.72, height: h * 0.16), cornerRadius: 6)
            c.fill(pillow, with: .color(hue?.soft ?? K.surfaceSunken)); c.stroke(pillow, with: .color(stroke), lineWidth: 1.5)
            lines(1.5, stroke, [(at(0, 0.29), at(1, 0.29)), (at(0, 0.36), at(1, 0.36))])
        case "fridge":
            box(fill, stroke, 5)
            lines(1.5, stroke, [(at(0, 0.8), at(1, 0.8))])
            lines(3, stroke, [(at(0.16, 0.9), at(0.42, 0.9))])
            lines(1.5, K.blue.vivid, [(at(0.5, 0.2), at(0.5, 0.6)), (at(0.33, 0.3), at(0.67, 0.5)), (at(0.67, 0.3), at(0.33, 0.5))])
        case "server":
            box(fill, stroke, 3)
            let units = max(3, Int(h / 20))
            let uh = (h - 8) / CGFloat(units)
            for i in 0..<units {
                let top = r.minY + 4 + CGFloat(i) * uh
                c.stroke(Path(roundedRect: CGRect(x: r.minX + 5, y: top + 1.5, width: max(1, w - 10), height: max(1, uh - 3)), cornerRadius: 1.5), with: .color(stroke), lineWidth: 1)
                c.fill(Path(ellipseIn: CGRect(x: r.maxX - 14, y: top + uh / 2 - 2, width: 4, height: 4)), with: .color(K.green.vivid))
            }
        case "label": break
        case "tv", "whiteboard": c.fill(Path(r), with: .color(it.type == "tv" ? K.ink : stroke))
        case "restroom", "kitchen": box(hue?.soft ?? K.surfaceSunken, stroke, 6, 2)
        default: box(fill, stroke, it.type == "sofa" ? 10 : 4)
        }
        if let label = it.label, !label.isEmpty {
            let size = it.type == "label" ? min(max(h * 0.55, 12), 64) : 18
            let text = Text(label).font(.system(size: size, weight: .medium)).foregroundColor(it.type == "label" ? (hue?.ink ?? K.ink) : K.inkMuted)
            // The middle of an L-shaped room may be outside it: its name goes by the top-left corner.
            if let p = corners.min(by: { $0.x + $0.y < $1.x + $1.y }), corners.count > 2 {
                c.draw(c.resolve(text), at: CGPoint(x: p.x + 12, y: p.y + 12), anchor: .topLeading)
            } else {
                c.draw(c.resolve(text), at: .zero, anchor: .center)
            }
        }
    }
}
