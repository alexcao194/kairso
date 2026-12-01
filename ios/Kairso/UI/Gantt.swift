import SwiftUI

/// Zoom levels and width of one day, as in web/components/project/Gantt.tsx.
enum GanttZoom: String, CaseIterable, Hashable {
    case day, week, month, quarter, year
    var pointsPerDay: CGFloat {
        switch self { case .day: return 44; case .week: return 16; case .month: return 6; case .quarter: return 2.2; case .year: return 0.6 }
    }
    var label: String { L("gantt_\(rawValue)") }
}

struct GanttBar {
    let start: Date
    let end: Date
    let color: Color
    var label: String = ""
}

/// One line of the chart: a title (with optional code and status dot) and its bars.
struct GanttRow: Identifiable {
    let id: String
    let title: String
    var code: String?
    var dot: Color?
    let bars: [GanttBar]
    let onTap: () -> Void
}

private struct HeaderCell: Hashable {
    let label: String
    let days: Int
}

/// Gantt chart for phones: the time scale scrolls sideways and stays pinned while rows
/// scroll down; each row shows its title right above its bar.
struct GanttView: View {
    let rows: [GanttRow]
    var defaultZoom: GanttZoom = .week
    var banner: String?
    let emptyText: String
    @State private var zoom: GanttZoom?

    private let cal = Calendar.current
    private var current: GanttZoom { zoom ?? defaultZoom }

    var body: some View {
        let today = cal.startOfDay(for: Date())
        let all = rows.flatMap { $0.bars.flatMap { [$0.start, $0.end] } } + [today]
        let minD = cal.startOfDay(for: all.min()!)
        let origin = mondayOnOrBefore(cal.date(byAdding: .day, value: -7, to: minD)!)
        let days = max(30, dayIndex(cal.date(byAdding: .day, value: 21, to: all.max()!)!, origin))
        let px = current.pointsPerDay
        let width = CGFloat(days) * px
        let todayX = CGFloat(dayIndex(today, origin)) * px + px / 2
        let header = buildHeader(origin: origin, days: days, zoom: current)
        // "Today" scrolls to the first row still running today, so the screen isn't empty.
        let target = rows.first { $0.bars.contains { $0.end >= today } }?.id ?? rows.last?.id

        VStack(spacing: 0) {
            ScrollViewReader { proxy in
                VStack(spacing: 0) {
                    HStack {
                        Picker("", selection: Binding(get: { current }, set: { zoom = $0 })) {
                            ForEach(GanttZoom.allCases, id: \.self) { Text($0.label).tag($0) }
                        }
                        .pickerStyle(.segmented)
                        .labelsHidden()
                        Button(L("gantt_today")) { withAnimation { proxy.scrollTo("today", anchor: .leading) } }
                            .font(.subheadline)
                    }
                    .padding(.horizontal, 16).padding(.vertical, 8)
                    if let banner {
                        Text(banner).font(.footnote).foregroundStyle(.secondary).frame(maxWidth: .infinity, alignment: .leading)
                            .padding(.horizontal, 16).padding(.bottom, 6)
                    }
                    if rows.isEmpty {
                        EmptyStateView(text: emptyText, systemImage: "chart.bar.xaxis")
                        Spacer()
                    } else {
                        ScrollView([.horizontal, .vertical]) {
                            LazyVStack(alignment: .leading, spacing: 0, pinnedViews: [.sectionHeaders]) {
                                Section {
                                    ForEach(rows) { row in rowView(row, origin: origin, px: px, width: width, anchorX: row.id == target ? todayX : nil) }
                                } header: {
                                    headerView(header, px: px, width: width, todayX: todayX)
                                }
                            }
                            .frame(width: width, alignment: .leading)
                            .overlay(alignment: .topLeading) {
                                Rectangle().fill(Color.accentColor).frame(width: 1.5).offset(x: todayX).allowsHitTesting(false)
                            }
                        }
                        .task(id: current) { try? await Task.sleep(nanoseconds: 50_000_000); proxy.scrollTo("today", anchor: .leading) }
                    }
                }
            }
        }
    }

    private func mondayOnOrBefore(_ d: Date) -> Date {
        let weekday = cal.component(.weekday, from: d)  // 1 = Sunday
        return cal.date(byAdding: .day, value: -((weekday + 5) % 7), to: cal.startOfDay(for: d))!
    }

    private func dayIndex(_ d: Date, _ origin: Date) -> Int {
        cal.dateComponents([.day], from: origin, to: cal.startOfDay(for: d)).day ?? 0
    }

    private func buildHeader(origin: Date, days: Int, zoom: GanttZoom) -> ([HeaderCell], [HeaderCell]) {
        var top: [HeaderCell] = [], bottom: [HeaderCell] = []
        let yearly = zoom == .quarter || zoom == .year
        var i = 0
        while i < days {
            let d = cal.date(byAdding: .day, value: i, to: origin)!
            let comps = cal.dateComponents([.year, .month, .day], from: d)
            let monthStart = cal.date(from: DateComponents(year: comps.year, month: comps.month, day: 1))!
            let next = yearly ? cal.date(from: DateComponents(year: comps.year! + 1, month: 1, day: 1))! : cal.date(byAdding: .month, value: 1, to: monthStart)!
            let tl = max(1, min(days - i, dayIndex(next, origin) - i))
            top.append(HeaderCell(label: yearly ? "\(comps.year!)" : String(format: L("gantt_month_label"), comps.month!, comps.year!), days: tl))  // no locale: no thousands separator in years
            var j = 0
            while j < tl {
                let b = cal.date(byAdding: .day, value: j, to: d)!
                let bc = cal.dateComponents([.year, .month, .day, .weekday], from: b)
                let bMonthStart = cal.date(from: DateComponents(year: bc.year, month: bc.month, day: 1))!
                let toNextMonth = dayIndex(cal.date(byAdding: .month, value: 1, to: bMonthStart)!, origin) - dayIndex(b, origin)
                var step = 1
                var label = "\(bc.day!)"
                switch zoom {
                case .day: break
                case .week: step = min(tl - j, 7 - ((bc.weekday! + 5) % 7))
                case .month: step = min(tl - j, toNextMonth); label = "T\(bc.month!)"
                case .quarter, .year: step = min(tl - j, toNextMonth); label = "\(bc.month!)"
                }
                step = max(1, step)
                bottom.append(HeaderCell(label: label, days: step))
                j += step
            }
            i += tl
        }
        return (top, bottom)
    }

    private func headerView(_ h: ([HeaderCell], [HeaderCell]), px: CGFloat, width: CGFloat, todayX: CGFloat) -> some View {
        VStack(spacing: 0) {
            HStack(spacing: 0) {
                ForEach(Array(h.0.enumerated()), id: \.offset) { _, c in
                    Text(c.label).font(.caption.weight(.semibold)).lineLimit(1).padding(.horizontal, 6)
                        .frame(width: CGFloat(c.days) * px, height: 24, alignment: .leading).clipped()
                }
            }
            HStack(spacing: 0) {
                ForEach(Array(h.1.enumerated()), id: \.offset) { _, c in
                    let w = CGFloat(c.days) * px
                    Text(w >= 14 ? c.label : "").font(.caption2.monospacedDigit()).foregroundStyle(.secondary).lineLimit(1)
                        .frame(width: w, height: 20)
                }
            }
            Divider()
        }
        .frame(width: width, alignment: .leading)
        .background(.bar)
    }

    private func rowView(_ r: GanttRow, origin: Date, px: CGFloat, width: CGFloat, anchorX: CGFloat?) -> some View {
        let first = r.bars.map(\.start).min() ?? origin
        return Button(action: r.onTap) {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    if let dot = r.dot { Circle().fill(dot).frame(width: 8, height: 8) }
                    if let code = r.code { Text(code).font(.caption.monospaced()).foregroundStyle(.secondary) }
                    Text(r.title).font(.subheadline).foregroundStyle(.primary).lineLimit(1)
                }
                .frame(maxWidth: 300, alignment: .leading)
                .offset(x: CGFloat(dayIndex(first, origin)) * px)
                ZStack(alignment: .topLeading) {
                    Color.clear.frame(width: width, height: 16)
                    ForEach(Array(r.bars.enumerated()), id: \.offset) { _, b in
                        let w = max(6, CGFloat(dayIndex(b.end, origin) - dayIndex(b.start, origin) + 1) * px)
                        RoundedRectangle(cornerRadius: 4, style: .continuous).fill(b.color)
                            .frame(width: w, height: 16)
                            .overlay(alignment: .leading) {
                                if w > 60, !b.label.isEmpty {
                                    Text(b.label).font(.caption2.weight(.medium)).foregroundStyle(.white).lineLimit(1).padding(.horizontal, 6)
                                }
                            }
                            .offset(x: CGFloat(dayIndex(b.start, origin)) * px)
                    }
                }
            }
            .padding(.vertical, 6)
            .frame(width: width, alignment: .leading)
            .contentShape(Rectangle())
            .overlay(alignment: .topLeading) {
                if let anchorX {
                    // Scroll anchor for "Today": 120pt left of the today line, raised above the
                    // pinned time scale. Padding/alignment guides (not offset) move its layout frame.
                    Color.clear.frame(width: 1, height: 1).id("today")
                        .padding(.leading, max(0, anchorX - 120))
                        .alignmentGuide(.top) { _ in 56 }
                }
            }
        }
        .buttonStyle(.plain)
    }
}
