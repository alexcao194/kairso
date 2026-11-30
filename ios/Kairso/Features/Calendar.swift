import SwiftUI

enum DayState: String {
    case full, late, missed, off, pending, upcoming, extra
    var label: String { L("cal_day_\(rawValue)") }
    var hue: Hue? {
        switch self {
        case .full: return K.green; case .late: return K.amber; case .missed: return K.rose; case .pending: return K.violet
        case .upcoming: return K.blue; case .extra: return K.teal; case .off: return nil
        }
    }
}

/// Attendance outcome of one day, from the registered schedule and the check-ins.
func dayState(schedule: CalendarScheduleInfo?, sessions: [CalendarSessionInfo]?, date: Date) -> DayState {
    let planned = schedule?.sessions ?? []
    let attended = (sessions ?? []).filter { $0.checkIn != nil }
    let cal = Calendar.current
    let today = cal.startOfDay(for: Date())
    let day = cal.startOfDay(for: date)
    if schedule?.status == "pending" { return .pending }
    if planned.isEmpty { return attended.isEmpty ? .off : .extra }
    if day > today { return .upcoming }
    if attended.isEmpty { return day == today ? .upcoming : .missed }
    let firstIn = attended.compactMap { parseDate($0.checkIn?.recordedAt) }.min()
    let lastOut = attended.compactMap { parseDate($0.checkOut?.recordedAt) }.max()
    let start = planned.compactMap { parseDate($0.startAt) }.min()
    let end = planned.compactMap { parseDate($0.endAt) }.max()
    let late = firstIn != nil && start != nil && firstIn! > start!.addingTimeInterval(300)
    let early = day != today && (lastOut == nil || (end != nil && lastOut! < end!.addingTimeInterval(-300)))
    return late || early ? .late : .full
}

struct CalendarView: View {
    @State var initialTab: String
    @Environment(WorkspaceContext.self) private var ws

    var body: some View {
        let tabs = ["month", "schedule", "requests", "reports", "team", "late"].filter { $0 != "team" || ws.isAdmin || ws.can("attendance.view_all") }
        VStack(spacing: 0) {
            ChipRow(options: tabs, selected: $initialTab) { L("cal_tab_\($0)") }.background(K.surface)
            Divider()
            Group {
                switch initialTab {
                case "schedule": ScheduleTab()
                case "requests": RequestsTab()
                case "reports": ReportsTab()
                case "team": TeamTab()
                case "late": LateTab()
                default: MonthTab()
                }
            }
            .frame(maxHeight: .infinity)
        }
        .background(K.bg)
        .navigationTitle(L("cal_title"))
        .navigationBarTitleDisplayMode(.inline)
        .tabRootToolbar()
    }
}

private struct MonthTab: View {
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @State private var month = Calendar.current.date(from: Calendar.current.dateComponents([.year, .month], from: Date()))!
    @State private var selected = Calendar.current.startOfDay(for: Date())
    @State private var days = Query<[String: CalendarDayResponse]>()
    @State private var stats = Query<MyAttendanceStatisticsResponse?>()

    var body: some View {
        ScrollView {
            VStack(spacing: 0) {
                CheckInCard { Task { await days.reload(); await stats.reload() } }
                if let s = stats.data ?? nil {
                    SectionHeader(L("cal_stats_title"))
                    MetricStrip(metrics: [
                        Metric(label: L("cal_stats_hours"), value: hoursShort(s.attendanceHours), hue: K.green, systemImage: "briefcase"),
                        Metric(label: L("cal_stats_registered"), value: hoursShort(s.registeredHours), hue: K.blue, systemImage: "calendar.badge.clock"),
                        Metric(label: L("cal_stats_late_days"), value: fmtNumber(s.lateDays), hue: K.amber, systemImage: "timer"),
                        Metric(label: L("cal_stats_early_days"), value: fmtNumber(s.earlyLeaveDays), hue: K.orange, systemImage: "figure.walk.departure"),
                        Metric(label: L("cal_stats_task_hours"), value: hoursShort(s.estimatedTaskHours), hue: K.violet, systemImage: "clock"),
                    ])
                }
                KCard {
                    HStack {
                        Button { month = Calendar.current.date(byAdding: .month, value: -1, to: month)! } label: { Image(systemName: "chevron.left") }
                        Spacer()
                        Text(month.formatted(.dateTime.month(.wide).year())).font(.headline)
                        Spacer()
                        Button { month = Calendar.current.date(byAdding: .month, value: 1, to: month)! } label: { Image(systemName: "chevron.right") }
                    }
                    .padding(12)
                    MonthGrid(month: month, days: days.data ?? [:], selected: $selected)
                    HStack(spacing: 10) {
                        ForEach([DayState.full, .late, .missed, .pending], id: \.self) { s in
                            HStack(spacing: 4) { Circle().fill(s.hue!.vivid).frame(width: 7, height: 7); Text(s.label).font(.caption2).foregroundStyle(K.inkMuted) }
                        }
                    }
                    .padding(12)
                }
                .padding(16)
                DayDetails(date: selected, day: days.data?[dayKey(selected)])
            }
            .padding(.bottom, 24)
        }
        .refreshable { await days.reload(); await stats.reload() }
        .query(days, id: monthKey(month), topics: [.attendance, .schedules]) {
            let end = Calendar.current.date(byAdding: DateComponents(month: 1, day: -1), to: month)!
            let list = try await app.api.listMyCalendarEvents(workspaceId: ws.id, from: dayKey(month), to: dayKey(end))
            return Dictionary(list.map { (String(($0.date ?? "").prefix(10)), $0) }, uniquingKeysWith: { a, _ in a })
        }
        .query(stats, id: monthKey(month), topics: [.attendance]) { try? await app.api.getMyAttendanceStatistics(workspaceId: ws.id, month: monthKey(month)) }
    }
}

private struct MonthGrid: View {
    let month: Date
    let days: [String: CalendarDayResponse]
    @Binding var selected: Date

    var body: some View {
        let cal = Calendar(identifier: .iso8601)
        let count = cal.range(of: .day, in: .month, for: month)!.count
        let lead = (cal.component(.weekday, from: month) + 5) % 7
        let today = Calendar.current.startOfDay(for: Date())
        let symbols = { var s = Calendar.current.veryShortStandaloneWeekdaySymbols; s.append(s.removeFirst()); return s }()
        LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 2), count: 7), spacing: 2) {
            ForEach(symbols.indices, id: \.self) { Text(symbols[$0]).font(.caption2).foregroundStyle(K.inkFaint) }
            ForEach(0..<(lead + count), id: \.self) { i in
                if i < lead { Color.clear.frame(height: 44) } else {
                    let date = cal.date(byAdding: .day, value: i - lead, to: month)!
                    let d = days[dayKey(date)]
                    let state = dayState(schedule: d?.schedule, sessions: d?.sessions, date: date)
                    let weekend = [1, 7].contains(Calendar.current.component(.weekday, from: date))
                    Button { selected = date } label: {
                        VStack(spacing: 2) {
                            Text("\(cal.component(.day, from: date))").font(.mono(13, date == today ? .bold : .regular)).foregroundStyle(K.ink)
                            HStack(spacing: 2) {
                                if let h = state.hue { Circle().fill(h.vivid).frame(width: 6, height: 6) }
                                if !(d?.events ?? []).isEmpty { Circle().fill(K.pink.vivid).frame(width: 6, height: 6) }
                            }
                            .frame(height: 6)
                        }
                        .frame(maxWidth: .infinity, minHeight: 44)
                        .background(date == selected ? K.accentSoft : weekend ? K.surfaceSunken : .clear, in: RoundedRectangle(cornerRadius: 8))
                        .overlay(RoundedRectangle(cornerRadius: 8).stroke(date == today ? K.accent : .clear, lineWidth: 2))
                    }
                    .buttonStyle(.plain)
                }
            }
        }
        .padding(.horizontal, 8)
    }
}

private struct DayDetails: View {
    let date: Date
    let day: CalendarDayResponse?
    var body: some View {
        let state = dayState(schedule: day?.schedule, sessions: day?.sessions, date: date)
        VStack(spacing: 0) {
            SectionHeader(title: fmtDate(date)) { if let h = state.hue { Pill(text: state.label, hue: h, dot: true) } }
            KCard {
                let planned = day?.schedule?.sessions ?? []
                let attended = day?.sessions ?? []
                let events = day?.events ?? []
                if planned.isEmpty && attended.isEmpty && events.isEmpty { EmptyStateView(text: L("cal_no_events")) }
                ForEach(Array(planned.enumerated()), id: \.offset) { _, s in
                    HStack(spacing: 10) { IconTile(systemImage: "calendar.badge.clock", hue: K.blue); Text(L("cal_session", fmtTime(s.startAt), fmtTime(s.endAt))) }.padding(10)
                }
                ForEach(Array(attended.enumerated()), id: \.offset) { _, s in
                    HStack(spacing: 10) {
                        IconTile(systemImage: "arrow.right.circle", hue: K.green)
                        VStack(alignment: .leading) {
                            Text(L("cal_in_out", fmtTime(s.checkIn?.recordedAt), s.checkOut.map { fmtTime($0.recordedAt) } ?? "—"))
                            if let d = s.checkIn?.distanceMeters { Text(L("cal_distance", fmtNumber(d, 0))).font(.caption).foregroundStyle(K.inkFaint) }
                        }
                    }
                    .padding(10)
                }
                ForEach(Array(events.enumerated()), id: \.offset) { _, e in
                    let birthday = e.type == "birthday"
                    HStack(spacing: 10) {
                        IconTile(systemImage: birthday ? "gift" : "party.popper", hue: birthday ? K.pink : K.orange)
                        VStack(alignment: .leading) { Text(e.title ?? ""); Text(L(birthday ? "cal_event_birthday" : "cal_event_holiday")).font(.caption).foregroundStyle(K.inkFaint) }
                    }
                    .padding(10)
                }
            }
            .padding(.horizontal, 16)
        }
    }
}

/// Today's attendance: where you are relative to the office and the next action.
private struct CheckInCard: View {
    let onChanged: () -> Void
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @State private var status: AttendanceStatusResponse?
    @State private var today = Query<CalendarDayResponse?>()
    @State private var busy = false

    var body: some View {
        KCard {
            VStack(alignment: .leading, spacing: 10) {
                Text(fmtDate(Date())).font(.caption).foregroundStyle(K.inkFaint)
                let last = (today.data??.sessions ?? []).last { $0.checkIn != nil }
                if let last {
                    Text(L("cal_checked_in", fmtTime(last.checkIn?.recordedAt))).font(.headline)
                    if let out = last.checkOut { Text(L("cal_checked_out", fmtTime(out.recordedAt))).foregroundStyle(K.inkMuted) }
                } else {
                    Text(L("home_not_checked_in")).font(.headline)
                }
                if !LocationProvider.shared.authorized {
                    Text(L("cal_location_needed")).font(.caption).foregroundStyle(K.amber.ink)
                } else if status?.isConfigured == false {
                    Text(L("cal_not_configured")).font(.caption).foregroundStyle(K.inkFaint)
                } else if let s = status {
                    HStack {
                        if let d = s.distanceMeters { Mono(L("cal_distance", fmtNumber(d, 0))) }
                        if s.valid == false { Pill(text: s.validationMsg ?? "", hue: K.rose) }
                    }
                }
                let isOut = status?.nextAction == .checkOut
                Button {
                    busy = true
                    Task {
                        await app.run {
                            let body = await LocationProvider.shared.attendanceBody()
                            if isOut { _ = try await app.api.checkOut(workspaceId: ws.id, body: body) } else { _ = try await app.api.checkIn(workspaceId: ws.id, body: body) }
                            app.realtime.invalidate(.attendance)
                            await refresh()
                            onChanged()
                        }
                        busy = false
                    }
                } label: {
                    HStack { if busy { ProgressView() }; Label(L(isOut ? "cal_check_out" : "cal_check_in"), systemImage: isOut ? "rectangle.portrait.and.arrow.right" : "arrow.right.to.line") }.frame(maxWidth: .infinity)
                }
                .primaryAction()
                .disabled(busy)
            }
            .padding(16)
        }
        .padding(16)
        .task { await refresh() }
        .query(today, id: ws.id, topics: [.attendance]) {
            let k = dayKey(Date())
            return try await app.api.listMyCalendarEvents(workspaceId: ws.id, from: k, to: k).first
        }
    }

    private func refresh() async {
        let body = await LocationProvider.shared.attendanceBody()
        status = try? await app.api.checkAttendanceStatus(workspaceId: ws.id, body: body)
        await today.reload()
    }
}
