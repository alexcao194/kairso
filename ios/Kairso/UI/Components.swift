import SwiftUI

// MARK: States

struct LoadingView: View {
    var body: some View { ProgressView().frame(maxWidth: .infinity, minHeight: 160) }
}

struct ErrorStateView: View {
    let error: Error
    var retry: (() -> Void)?
    var body: some View {
        VStack(spacing: 8) {
            Image(systemName: "exclamationmark.triangle").font(.title2).foregroundStyle(K.danger)
            Text(L("common_error")).font(.headline)
            Text(error.localizedDescription).font(.footnote).foregroundStyle(K.inkFaint).multilineTextAlignment(.center).lineLimit(3)
            if let retry { Button(L("common_retry"), action: retry).buttonStyle(.bordered) }
        }
        .padding(32).frame(maxWidth: .infinity)
    }
}

struct EmptyStateView: View {
    let text: String
    var systemImage = "tray"
    var body: some View {
        VStack(spacing: 10) {
            Image(systemName: systemImage).font(.system(size: 30)).foregroundStyle(K.inkDisabled)
            Text(text).font(.subheadline).foregroundStyle(K.inkFaint).multilineTextAlignment(.center)
        }
        .padding(.vertical, 40).padding(.horizontal, 24).frame(maxWidth: .infinity)
    }
}

// MARK: Chips

struct Pill: View {
    let text: String
    let hue: Hue
    var dot = false
    var body: some View {
        HStack(spacing: 5) {
            if dot { Circle().fill(hue.vivid).frame(width: 6, height: 6) }
            Text(text).font(.caption2.weight(.medium)).foregroundStyle(hue.ink).lineLimit(1)
        }
        .padding(.horizontal, 8).padding(.vertical, 3)
        .background(hue.soft, in: Capsule())
    }
}

struct StatusChip: View {
    let status: TaskStatus?
    var body: some View {
        let c = K.status(status)
        HStack(spacing: 5) {
            Circle().fill(c.dot).frame(width: 6, height: 6)
            Text((status ?? .backlog).label).font(.caption2.weight(.medium)).foregroundStyle(c.fg).lineLimit(1)
        }
        .padding(.horizontal, 8).padding(.vertical, 3)
        .background(c.bg, in: Capsule())
    }
}

struct StatusDot: View {
    let status: TaskStatus?
    var size: CGFloat = 8
    var body: some View { Circle().fill(K.status(status).dot).frame(width: size, height: size) }
}

/// Status as a ring (open), ring with a dot (in progress / review), or a filled check (done).
struct StatusRing: View {
    let status: TaskStatus?
    var size: CGFloat = 20
    var body: some View {
        let c = K.status(status).dot
        switch status {
        case .done, .canceled:
            Circle().fill(c).frame(width: size, height: size)
                .overlay(Image(systemName: status == .done ? "checkmark" : "xmark").font(.system(size: size * 0.5, weight: .bold)).foregroundStyle(.white))
        default:
            Circle().strokeBorder(c, lineWidth: 2).frame(width: size, height: size)
                .overlay { if status == .inProgress || status == .review { Circle().fill(c).frame(width: size * 0.4, height: size * 0.4) } }
        }
    }
}

/// Priority as a small glyph: 3/2/1 signal bars for P1/P2/P3, a red "!" tile for P0 (urgent).
/// `showLabel` adds the name, for detail screens.
struct PriorityTag: View {
    let level: Int?
    var showLabel = false
    var body: some View {
        if let level {
            let h = K.priority(level)
            HStack(spacing: 6) {
                if level <= 0 {
                    RoundedRectangle(cornerRadius: 4, style: .continuous).fill(h.vivid).frame(width: 14, height: 14)
                        .overlay(Text("!").font(.system(size: 10, weight: .heavy)).foregroundStyle(.white))
                } else {
                    HStack(alignment: .bottom, spacing: 2) {
                        ForEach(1...3, id: \.self) { i in
                            RoundedRectangle(cornerRadius: 1).fill(i <= 4 - level ? h.vivid : Color(.systemGray4))
                                .frame(width: 3, height: CGFloat(4 + 4 * (i - 1)))
                        }
                    }
                    .frame(width: 14, height: 14, alignment: .bottom)
                }
                if showLabel { Text(priorityLabel(level)).font(.caption.weight(.medium)).foregroundStyle(h.ink) }
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(priorityLabel(level))
        }
    }
}

struct LabelChip: View {
    let name: String?
    let color: String?
    var body: some View {
        HStack(spacing: 4) {
            Circle().fill(Color(hexString: color) ?? K.inkFaint).frame(width: 7, height: 7)
            Text(name ?? "").font(.caption2).foregroundStyle(K.inkMuted).lineLimit(1)
        }
        .padding(.horizontal, 7).padding(.vertical, 2)
        .overlay(Capsule().stroke(K.border, lineWidth: 1))
    }
}

struct CountBadge: View {
    let count: Int
    var danger = false
    var body: some View {
        if count > 0 {
            Text(count > 99 ? "99+" : "\(count)")
                .font(.mono(11, .semibold))
                .foregroundStyle(danger ? .white : K.inkMuted)
                .padding(.horizontal, 6).padding(.vertical, 1)
                .background(danger ? K.rose.vivid : K.border, in: Capsule())
        }
    }
}

struct Mono: View {
    let text: String
    var color: Color = K.inkFaint
    var size: CGFloat = 12
    init(_ text: String, color: Color = K.inkFaint, size: CGFloat = 12) { self.text = text; self.color = color; self.size = size }
    var body: some View { Text(text).font(.mono(size)).foregroundStyle(color).lineLimit(1) }
}

// MARK: People

struct AvatarView: View {
    let name: String?
    var url: String?
    var size: CGFloat = 28
    var seed: String?
    /// The person's user id: the avatar then opens their profile. Not for sheets, which would cover it.
    var profileId: String?
    var body: some View {
        if let profileId, !profileId.isEmpty { ProfileLink(userId: profileId, name: name) { circle } } else { circle }
    }

    private var circle: some View {
        ZStack {
            Circle().fill(K.hue(for: seed ?? name).vivid)
            Text(initials(name)).font(.system(size: size * 0.38, weight: .semibold)).foregroundStyle(.white)
            if let url, let u = URL(string: url), !url.isEmpty {
                CachedImage(url: u)
                    .clipShape(Circle())
            }
        }
        .frame(width: size, height: size)
        .accessibilityLabel(name ?? "")
    }
}

private struct ProfileLink<Label: View>: View {
    let userId: String
    let name: String?
    @ViewBuilder let label: () -> Label
    @EnvironmentObject private var router: Router
    var body: some View {
        // Borderless, so that inside a List row only the avatar takes this tap.
        Button { router.go(.profile(userId)) } label: { label().contentShape(Circle().inset(by: -6)) }
            .buttonStyle(.borderless)
            .accessibilityLabel(L("profile_view_of", name ?? ""))
    }
}

struct AvatarGroup: View {
    let people: [(String?, String?)]
    var size: CGFloat = 22
    var max = 3
    var body: some View {
        HStack(spacing: -6) {
            ForEach(Array(people.prefix(max).enumerated()), id: \.offset) { _, p in
                AvatarView(name: p.0, url: p.1, size: size).overlay(Circle().stroke(K.surface, lineWidth: 1.5))
            }
            if people.count > max {
                Text("+\(people.count - max)").font(.system(size: 10)).foregroundStyle(K.inkMuted)
                    .frame(width: size, height: size).background(K.border, in: Circle())
            }
        }
    }
}

// MARK: Layout

struct SectionHeader<Trailing: View>: View {
    let title: String
    var count: Int?
    @ViewBuilder var trailing: () -> Trailing
    var body: some View {
        HStack(spacing: 6) {
            Text(title).font(.footnote).foregroundStyle(.secondary).textCase(.uppercase)
            if let count { CountBadge(count: count) }
            Spacer()
            trailing()
        }
        .padding(.horizontal, 32).padding(.top, 20).padding(.bottom, 6)
    }
}

extension SectionHeader where Trailing == EmptyView {
    init(_ title: String, count: Int? = nil) { self.init(title: title, count: count) { EmptyView() } }
}

/// A grouped container, drawn like an inset-grouped list section.
struct KCard<Content: View>: View {
    @ViewBuilder let content: () -> Content
    var body: some View {
        VStack(alignment: .leading, spacing: 0, content: content)
            .background(K.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
    }
}

/// Label (108pt) + value, used on detail screens.
struct PropertyRow<Content: View>: View {
    let label: String
    @ViewBuilder let content: () -> Content
    var body: some View {
        HStack(spacing: 6) {
            Text(label).font(.subheadline).foregroundStyle(K.inkFaint).frame(width: 108, alignment: .leading)
            content()
            Spacer(minLength: 0)
        }
        .frame(minHeight: 44)
        .padding(.horizontal, 16)
        .contentShape(Rectangle())
    }
}

struct IconTile: View {
    let systemImage: String
    let hue: Hue
    var size: CGFloat = 30
    var body: some View {
        Image(systemName: systemImage).font(.system(size: size * 0.5, weight: .medium)).foregroundStyle(hue.ink)
            .frame(width: size, height: size).background(hue.soft, in: RoundedRectangle(cornerRadius: 8))
    }
}

struct ProgressBar: View {
    let done: Int
    let total: Int
    var color: Color = K.green.vivid
    var body: some View {
        GeometryReader { g in
            ZStack(alignment: .leading) {
                Capsule().fill(K.border)
                Capsule().fill(color).frame(width: total == 0 ? 0 : g.size.width * CGFloat(done) / CGFloat(total))
            }
        }
        .frame(height: 4)
    }
}

struct Metric: Identifiable {
    let id = UUID()
    let label: String
    let value: String
    let hue: Hue
    let systemImage: String
    var action: (() -> Void)?
}

/// Summary tiles in a two-column grid, like the smart lists in Reminders.
struct MetricStrip: View {
    let metrics: [Metric]
    var body: some View {
        LazyVGrid(columns: [GridItem(.flexible(), spacing: 12), GridItem(.flexible(), spacing: 12)], spacing: 12) {
            ForEach(metrics) { m in
                Button { m.action?() } label: {
                    VStack(alignment: .leading, spacing: 8) {
                        HStack {
                            Image(systemName: m.systemImage)
                                .font(.body.weight(.semibold)).foregroundStyle(.white)
                                .frame(width: 32, height: 32).background(m.hue.vivid, in: Circle())
                            Spacer()
                            Text(m.value).font(.title2.weight(.bold)).monospacedDigit().foregroundStyle(K.ink).lineLimit(1).minimumScaleFactor(0.6)
                        }
                        Text(m.label).font(.subheadline.weight(.semibold)).foregroundStyle(.secondary).lineLimit(1)
                    }
                    .padding(12)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(K.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .contentShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.horizontal, 16)
    }
}

/// Single choice: a segmented control for up to four options, otherwise a row of
/// capsule filter buttons (as in Photos and Music).
struct ChipRow<T: Hashable>: View {
    let options: [T]
    @Binding var selected: T
    let label: (T) -> String
    var body: some View {
        if options.count <= 4 {
            Picker("", selection: $selected) {
                ForEach(options, id: \.self) { Text(label($0)).tag($0) }
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .padding(.horizontal, 16).padding(.vertical, 8)
        } else {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    ForEach(options, id: \.self) { o in
                        if o == selected {
                            Button(label(o)) { selected = o }.buttonStyle(.borderedProminent)
                        } else {
                            Button(label(o)) { selected = o }.buttonStyle(.bordered).tint(.primary)
                        }
                    }
                }
                .buttonBorderShape(.capsule)
                .controlSize(.small)
                .padding(.horizontal, 16).padding(.vertical, 8)
            }
        }
    }
}

/// Light Markdown for comments and descriptions; mention tokens become bold `@Name`.
struct MarkdownText: View {
    let md: String?
    var body: some View {
        let s = (md ?? "").replacingOccurrences(of: #"@\[([^\]]+)\]\(([^)]+)\)"#, with: "**@$1**", options: .regularExpression)
        let attributed = (try? AttributedString(markdown: s, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))) ?? AttributedString(s)
        Text(attributed).tint(K.accentInk)
    }
}

/// Group header for task lists.
struct GroupHeader: View {
    let title: String
    let count: Int
    var extra: String?
    var status: TaskStatus?
    var body: some View {
        HStack(spacing: 8) {
            if let status { StatusDot(status: status) }
            Text(title).font(.subheadline.weight(.semibold))
            CountBadge(count: count)
            Spacer()
            if let extra { Mono(extra) }
        }
        .padding(.horizontal, 16).padding(.vertical, 8)
        .frame(maxWidth: .infinity)
    }
}

extension View {
    /// Full-width prominent action (system `.borderedProminent`, large).
    func primaryAction() -> some View { buttonStyle(.borderedProminent).controlSize(.large) }
    /// Full-width secondary action (system `.bordered`, large).
    func secondaryAction() -> some View { buttonStyle(.bordered).controlSize(.large) }
}

/// Share sheet for exported files.
struct ShareSheet: UIViewControllerRepresentable {
    let items: [Any]
    func makeUIViewController(context: Context) -> UIActivityViewController { UIActivityViewController(activityItems: items, applicationActivities: nil) }
    func updateUIViewController(_ vc: UIActivityViewController, context: Context) {}
}

struct SharedFile: Identifiable {
    let id = UUID()
    let url: URL
}
