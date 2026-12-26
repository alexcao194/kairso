import SwiftUI

// MARK: Rules (web/lib/domain/attendance.ts)

/// Where a member stands on a day, in the order the list shows them.
enum LiveState: Int, CaseIterable {
    case working, absent, waiting, done, off

    func label(today: Bool) -> String {
        switch self {
        case .working: return L("team_working")
        case .absent: return L(today ? "team_absent_today" : "team_absent")
        case .waiting: return L(today ? "team_waiting_today" : "team_waiting")
        case .done: return L(today ? "team_done_today" : "team_done")
        case .off: return L("team_off")
        }
    }

    var hue: Hue {
        switch self {
        case .working: return K.green
        case .absent: return K.rose
        case .waiting: return K.amber
        case .done: return K.blue
        case .off: return Hue(ink: K.inkMuted, soft: K.border.opacity(0.5), line: K.border, vivid: K.inkFaint)
        }
    }
}

/// One member's day, in minutes from midnight.
struct TeamDay {
    struct Bar: Hashable {
        var start: Int, end: Int, label: String
        /// A shift that waits for approval, or a check-in with no check-out yet.
        var open = false
    }
    var state = LiveState.off
    var shifts: [Bar] = []
    var actual: [Bar] = []
    var hours: Double = 0
    var lateMinutes = 0

    init(_ day: MemberCalendarDay?, date: Date, now: Date) {
        let cal = Calendar.current
        let midnight = cal.startOfDay(for: date), today = cal.startOfDay(for: now)
        let isToday = midnight == today, past = midnight < today
        func mins(_ d: Date) -> Int { min(1440, max(0, Int((d.timeIntervalSince(midnight) / 60).rounded()))) }

        let sch = day?.schedule
        let pending = sch?.status == "pending"
        if sch?.status != "rejected" {
            shifts = (sch?.sessions ?? []).compactMap { s in
                guard let a = parseDate(s.startAt), let b = parseDate(s.endAt), b > a else { return nil }
                return Bar(start: mins(a), end: mins(b), label: "\(fmtTime(a))–\(fmtTime(b))", open: pending)
            }.sorted { $0.start < $1.start }
        }
        var firstIn: Int?
        var present: [(Date, Date)] = []
        for s in day?.sessions ?? [] {
            let i = parseDate(s.checkIn?.recordedAt), o = parseDate(s.checkOut?.recordedAt)
            if let i { firstIn = min(firstIn ?? mins(i), mins(i)) }
            switch (i, o) {
            case let (i?, o?):
                if o > i { present.append((i, o)) }
                actual.append(Bar(start: mins(i), end: max(mins(i), mins(o)), label: "\(fmtTime(i))–\(fmtTime(o))"))
            case let (i?, nil):
                if isToday, now > i { present.append((i, now)) }
                actual.append(Bar(start: mins(i), end: isToday ? max(mins(now), mins(i)) : mins(i), label: "\(fmtTime(i))–…", open: true))
            case let (nil, o?):
                actual.append(Bar(start: mins(o), end: mins(o), label: "…–\(fmtTime(o))"))
            default: break
            }
        }
        actual.sort { $0.start < $1.start }
        hours = mergeIntervals(present).reduce(0) { $0 + $1.1.timeIntervalSince($1.0) } / 3600

        let first = pending ? nil : shifts.first
        if let first, let firstIn { lateMinutes = max(0, firstIn - first.start) }
        if isToday, actual.contains(where: \.open) { state = .working }
        else if !actual.isEmpty { state = .done }
        else if let first, past || (isToday && mins(now) > first.start) { state = .absent }
        else if !shifts.isEmpty, !past { state = .waiting }
    }
}

// MARK: Screen

struct TeamTab: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @State private var mode = "day"
    @State private var day = Calendar.current.startOfDay(for: Date())
    @State private var month = startOfMonth(Date())
    @StateObject private var pending = Query<[WorkScheduleDayResponse]>()

    var body: some View {
        ScrollView {
            LazyVStack(spacing: 0, pinnedViews: .sectionHeaders) {
                if let list = pending.data, !list.isEmpty {
                    PendingSchedules(days: list) { block in Task { await app.run { try await block(); await pending.reload() } } }
                }
                Picker("", selection: $mode) {
                    Text(L("team_day")).tag("day")
                    Text(L("common_week")).tag("week")
                    Text(L("gantt_month")).tag("month")
                }
                .pickerStyle(.segmented).labelsHidden()
                .padding(.horizontal, 16).padding(.top, 12)
                switch mode {
                case "week": TeamWeek(monday: Binding(get: { mondayOf(day) }, set: { day = $0 })) { day = $0; mode = "day" }
                case "month": TeamMonth(month: $month)
                default: TeamDayView(day: $day)
                }
            }
            .padding(.bottom, 24)
        }
        .refreshable {
            // The other lists on screen listen to the same topics.
            app.realtime.invalidate(.attendance)
            await pending.reload()
        }
        .query(pending, id: ws.id, topics: [.schedules]) {
            guard ws.isAdmin || ws.can("attendance.manage") else { return [] }
            return try await app.api.listPendingWorkSchedules(workspaceId: ws.id, status: "pending", limit: 200).items ?? []
        }
    }
}

private func weekdayShort(_ d: Date) -> String { Calendar.current.veryShortStandaloneWeekdaySymbols[apiDow(d)] }
private func addDays(_ d: Date, _ n: Int) -> Date { Calendar.current.date(byAdding: .day, value: n, to: d)! }

// MARK: Schedules to approve

/// Every day asked for, with its shifts and notes, approved one by one or all together.
private struct PendingSchedules: View {
    let days: [WorkScheduleDayResponse]
    let act: (@escaping () async throws -> Void) -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    /// Closed at first: a long list of requests would push the timeline off the screen.
    @State private var open = false

    var body: some View {
        let groups = Dictionary(grouping: days) { $0.memberId ?? "" }
            .mapValues { $0.sorted { ($0.date ?? "") < ($1.date ?? "") } }
            .sorted { ($0.value.first?.memberName ?? "").localizedCompare($1.value.first?.memberName ?? "") == .orderedAscending }
        Button { withAnimation { open.toggle() } } label: {
            HStack(spacing: 10) {
                Image(systemName: "calendar.badge.clock").foregroundStyle(K.violet.ink)
                Text(L("cal_pending_schedules")).font(.subheadline.weight(.medium)).foregroundStyle(K.ink)
                Text("\(days.count)").font(.mono(12)).foregroundStyle(K.violet.ink).padding(.horizontal, 8).padding(.vertical, 2).background(K.violet.soft, in: Capsule())
                Spacer(minLength: 0)
                Image(systemName: "chevron.down").font(.footnote.weight(.semibold)).foregroundStyle(K.inkFaint).rotationEffect(.degrees(open ? 180 : 0))
            }
            .padding(14).background(K.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous)).contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .padding(.horizontal, 16).padding(.top, 12).padding(.bottom, open ? 10 : 0)
        ForEach(open ? groups : [], id: \.key) { id, days in
            KCard {
                VStack(alignment: .leading, spacing: 10) {
                    HStack(spacing: 10) {
                        AvatarView(name: days[0].memberName, url: days[0].memberAvatar, size: 32, profileId: id)
                        Text(days[0].memberName ?? "").font(.headline)
                    }
                    if let note = days.compactMap(\.weekNote).first(where: { !$0.isEmpty }) { noteText(L("cal_week_note"), note) }
                    ForEach(days, id: \.id) { d in
                        Divider()
                        row(d, member: id)
                    }
                    Divider()
                    HStack {
                        Button(L("cal_approve_all")) { act { _ = try await app.api.approveAllWorkSchedules(workspaceId: ws.id, memberId: id) } }
                            .buttonStyle(.borderedProminent)
                        Button(L("common_reject"), role: .destructive) { reject(id, days) }.buttonStyle(.bordered).tint(K.danger)
                    }
                }
                .padding(14)
            }
            .padding(.horizontal, 16).padding(.bottom, 10)
        }
    }

    private func row(_ d: WorkScheduleDayResponse, member: String) -> some View {
        let shifts = (d.sessions ?? []).sorted { ($0.startAt ?? "") < ($1.startAt ?? "") }
        return HStack(alignment: .top, spacing: 8) {
            VStack(alignment: .leading, spacing: 3) {
                Text(parseDay(d.date).map { "\(weekdayLabel(apiDow($0))) · \(fmtDayMonth($0))" } ?? "").font(.subheadline.weight(.medium))
                if shifts.isEmpty { Text(L("team_off")).font(.subheadline).foregroundStyle(K.inkFaint) }
                ForEach(shifts, id: \.id) { s in Mono("\(fmtTime(s.startAt))–\(fmtTime(s.endAt))", color: K.ink, size: 14) }
                if let n = d.note, !n.isEmpty { noteText(L("common_note"), n) }
            }
            Spacer(minLength: 0)
            Button { reject(member, [d]) } label: { icon("xmark", K.rose) }
                .accessibilityLabel(L("common_reject"))
            Button { act { _ = try await app.api.approveWorkSchedules(workspaceId: ws.id, memberId: member, body: UpdateWorkScheduleStatusRequest(dayIds: [d.id ?? ""])) } } label: { icon("checkmark", K.green) }
                .accessibilityLabel(L("common_approve"))
        }
    }

    private func reject(_ member: String, _ days: [WorkScheduleDayResponse]) {
        act { _ = try await app.api.rejectWorkSchedules(workspaceId: ws.id, memberId: member, body: UpdateWorkScheduleStatusRequest(dayIds: days.compactMap(\.id))) }
    }

    private func icon(_ name: String, _ hue: Hue) -> some View {
        Image(systemName: name).font(.subheadline.weight(.semibold)).foregroundStyle(hue.ink)
            .frame(width: 40, height: 40).background(hue.soft, in: Circle())
    }

    private func noteText(_ label: String, _ note: String) -> some View {
        Text("\(label): ").foregroundColor(K.inkFaint).font(.footnote) + Text(note).foregroundColor(K.inkMuted).font(.footnote)
    }
}

// MARK: Day timeline

private struct TeamDayView: View {
    @Binding var day: Date
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var data = Query<[MemberCalendarResponse]>()
    @State private var filter: Filter?

    private enum Filter: Hashable { case state(LiveState), late }

    var body: some View {
        TimelineView(.periodic(from: .now, by: 60)) { context in content(now: context.date) }
            .query(data, id: ws.id + dayKey(day), topics: [.schedules, .attendance]) {
                try await app.api.listMembersCalendar(workspaceId: ws.id, from: dayKey(day), to: dayKey(day), limit: 200).items ?? []
            }
    }

    @ViewBuilder private func content(now: Date) -> some View {
        let isToday = Calendar.current.isDate(day, inSameDayAs: now)
        let rows = rows(now: now)
        let visible = rows.filter { matches($0.1, filter) }
        let nowMin = isToday ? Int(now.timeIntervalSince(Calendar.current.startOfDay(for: now)) / 60) : nil
        let axis = Axis(rows.map(\.1), now: nowMin)
        VStack(spacing: 0) {
            HStack(spacing: 4) {
                step("chevron.left", -1)
                Spacer()
                DatePicker("", selection: Binding(get: { day }, set: { day = Calendar.current.startOfDay(for: $0) }), displayedComponents: .date).labelsHidden()
                Text(isToday ? L("common_today") : weekdayLabel(apiDow(day))).font(.subheadline).foregroundStyle(K.inkMuted)
                Spacer()
                step("chevron.right", 1)
            }
            .padding(.horizontal, 8).padding(.vertical, 6)
            if data.data == nil {
                if let e = data.error { ErrorStateView(error: e) { Task { await data.reload() } } } else { LoadingView() }
            } else if rows.isEmpty {
                EmptyStateView(text: L("team_no_data"), systemImage: "person.3")
            } else {
                chips(rows.map(\.1), isToday: isToday)
                VStack(spacing: 0) {
                    axisRow(axis)
                    if visible.isEmpty { EmptyStateView(text: L("team_no_match"), systemImage: "line.3.horizontal.decrease") }
                    ForEach(visible, id: \.0.memberId) { m, d in
                        Divider()
                        row(m, d, axis, isToday: isToday)
                    }
                }
                .background(K.surface)
                legend(isToday: isToday)
            }
        }
    }

    private typealias Row = (member: MemberCalendarResponse, day: TeamDay)

    private func rows(now: Date) -> [Row] {
        let key = dayKey(day)
        let list: [Row] = (data.data ?? []).map { m in
            (m, TeamDay(m.days?.first { ($0.date ?? "").hasPrefix(key) }, date: day, now: now))
        }
        return list.sorted { a, b in
            if a.day.state != b.day.state { return a.day.state.rawValue < b.day.state.rawValue }
            return (a.member.memberName ?? "").localizedCompare(b.member.memberName ?? "") == .orderedAscending
        }
    }

    private func chips(_ rows: [TeamDay], isToday: Bool) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                chip(L("common_all"), rows.count, nil, nil)
                ForEach(LiveState.allCases, id: \.self) { s in
                    let n = rows.filter { $0.state == s }.count
                    if n > 0 || filter == .state(s) { chip(s.label(today: isToday), n, s.hue, .state(s)) }
                }
                let late = rows.filter { $0.lateMinutes > 0 }.count
                if late > 0 || filter == .late { chip(L("cal_tab_late"), late, K.amber, .late) }
            }
            .padding(.horizontal, 16).padding(.bottom, 10)
        }
    }

    private func matches(_ d: TeamDay, _ f: Filter?) -> Bool {
        switch f {
        case nil: return true
        case .late: return d.lateMinutes > 0
        case .state(let s): return d.state == s
        }
    }

    private func step(_ icon: String, _ n: Int) -> some View {
        Button { day = addDays(day, n) } label: { Image(systemName: icon).frame(width: 44, height: 40).contentShape(Rectangle()) }
    }

    private func chip(_ label: String, _ count: Int, _ hue: Hue?, _ value: Filter?) -> some View {
        let on = filter == value
        return Button { filter = on ? nil : value } label: {
            HStack(spacing: 6) {
                if let hue { Circle().fill(hue.vivid).frame(width: 7, height: 7) }
                Text(label).font(.footnote.weight(on ? .semibold : .regular))
                Text("\(count)").font(.mono(12)).foregroundStyle(on ? K.accentInk : K.inkFaint)
            }
            .foregroundStyle(on ? K.accentInk : K.ink)
            .padding(.horizontal, 12).frame(minHeight: 34)
            .background(on ? K.accentSoft : K.surface, in: Capsule())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(on ? .isSelected : [])
    }

    // MARK: Rows

    /// The hours the day's bars span, on whole hours.
    struct Axis {
        let from: Int, to: Int, now: Int?
        init(_ rows: [TeamDay], now: Int?) {
            var lo = 8 * 60, hi = 18 * 60
            for b in rows.flatMap({ $0.shifts + $0.actual }) { lo = min(lo, b.start); hi = max(hi, b.end) }
            if let now { lo = min(lo, now); hi = max(hi, now) }
            from = lo / 60 * 60
            to = min(1440, (hi + 59) / 60 * 60)
            self.now = now
        }
        func x(_ m: Int, _ width: CGFloat) -> CGFloat { width * CGFloat(min(to, max(from, m)) - from) / CGFloat(to - from) }
        /// Few enough for their labels to fit a phone.
        var ticks: [Int] { Array(stride(from: from, through: to, by: to - from > 12 * 60 ? 180 : 120)) }
    }

    private func axisRow(_ axis: Axis) -> some View {
        GeometryReader { g in
            ForEach(axis.ticks, id: \.self) { t in
                // The last label would leave the screen if it were centred on its line.
                Text(String(format: "%02d:00", t / 60)).font(.mono(10)).foregroundStyle(K.inkFaint).fixedSize()
                    .position(x: min(max(axis.x(t, g.size.width), 14), g.size.width - 14), y: 13)
            }
        }
        .frame(height: 26).padding(.horizontal, 16)
        .accessibilityHidden(true)
    }

    private func row(_ m: MemberCalendarResponse, _ d: TeamDay, _ axis: Axis, isToday: Bool) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 10) {
                AvatarView(name: m.memberName, url: m.memberAvatar, size: 32, profileId: m.memberId)
                VStack(alignment: .leading, spacing: 3) {
                    Text(m.memberName ?? "").font(.subheadline.weight(.medium)).lineLimit(1)
                    HStack(spacing: 6) {
                        Pill(text: d.state.label(today: isToday), hue: d.state.hue)
                        if d.lateMinutes > 0 { Pill(text: L("team_late_min", d.lateMinutes), hue: K.amber) }
                        if d.shifts.contains(where: \.open) { Pill(text: L("cal_day_pending"), hue: K.violet) }
                    }
                }
                Spacer(minLength: 0)
                if d.hours > 0 { Mono(hoursShort(d.hours), color: K.ink, size: 14) }
            }
            if !d.shifts.isEmpty || !d.actual.isEmpty {
                track(d, axis)
                // Bars too short for their own label: say the times below.
                if (d.shifts + d.actual).contains(where: { Double($0.end - $0.start) < Double(axis.to - axis.from) * 0.2 }) { times(d) }
            }
        }
        .padding(.horizontal, 16).padding(.vertical, 10)
    }

    private func track(_ d: TeamDay, _ axis: Axis) -> some View {
        GeometryReader { g in
            let w = g.size.width
            ZStack(alignment: .topLeading) {
                ForEach(axis.ticks, id: \.self) { t in Rectangle().fill(K.border).frame(width: 0.5, height: 44).offset(x: axis.x(t, w)) }
                ForEach(d.shifts, id: \.self) { bar($0, $0.open ? K.violet : K.blue, dashed: $0.open, axis, w).offset(x: axis.x($0.start, w), y: 1) }
                ForEach(d.actual, id: \.self) { bar($0, $0.start == $0.end ? K.rose : K.green, dashed: false, axis, w).offset(x: axis.x($0.start, w), y: 23) }
                if let now = axis.now { Rectangle().fill(K.danger).frame(width: 1.5, height: 44).offset(x: axis.x(now, w)) }
            }
        }
        .frame(height: 44)
        .accessibilityElement()
        .accessibilityLabel(timesText(d))
    }

    private func bar(_ b: TeamDay.Bar, _ hue: Hue, dashed: Bool, _ axis: Axis, _ w: CGFloat) -> some View {
        let width = max(5, axis.x(b.end, w) - axis.x(b.start, w))
        let shape = RoundedRectangle(cornerRadius: 5)
        return shape.fill(hue.soft)
            .overlay(shape.strokeBorder(hue.vivid.opacity(0.7), style: StrokeStyle(lineWidth: 1, dash: dashed ? [3, 2] : [])))
            .overlay(alignment: .leading) {
                if width >= 72 { Text(b.label).font(.mono(10)).foregroundStyle(hue.ink).lineLimit(1).fixedSize().padding(.leading, 5) }
            }
            .frame(width: width, height: 20)
    }

    private func timesText(_ d: TeamDay) -> String {
        [d.shifts.isEmpty ? nil : L("cal_tab_schedule") + " " + d.shifts.map(\.label).joined(separator: ", "),
         d.actual.isEmpty ? nil : L("cal_stats_actual") + " " + d.actual.map(\.label).joined(separator: ", ")]
            .compactMap { $0 }.joined(separator: "\n")
    }

    private func times(_ d: TeamDay) -> some View {
        Text(timesText(d)).font(.caption).foregroundStyle(K.inkMuted).accessibilityHidden(true)
    }

    private func legend(isToday: Bool) -> some View {
        HStack(spacing: 14) {
            legendItem(L("cal_tab_schedule"), K.blue)
            legendItem(L("cal_stats_actual"), K.green)
            legendItem(L("cal_day_pending"), K.violet)
        }
        .padding(.horizontal, 16).padding(.vertical, 12).frame(maxWidth: .infinity, alignment: .leading)
    }

    private func legendItem(_ label: String, _ hue: Hue) -> some View {
        HStack(spacing: 5) {
            RoundedRectangle(cornerRadius: 3).fill(hue.soft).overlay(RoundedRectangle(cornerRadius: 3).strokeBorder(hue.vivid.opacity(0.7))).frame(width: 14, height: 10)
            Text(label).font(.caption2).foregroundStyle(K.inkMuted).lineLimit(1)
        }
    }
}

// MARK: Week

private struct TeamWeek: View {
    @Binding var monday: Date
    let open: (Date) -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var data = Query<[MemberCalendarResponse]>()

    var body: some View {
        let week = (0..<7).map { addDays(monday, $0) }
        VStack(spacing: 0) {
            WeekSwitcher(monday: $monday).padding(.horizontal, 8).padding(.vertical, 6)
            if let members = data.data {
                if members.isEmpty { EmptyStateView(text: L("cal_team_empty"), systemImage: "calendar") } else {
                    VStack(spacing: 0) {
                        ForEach(members, id: \.memberId) { m in
                            row(m, week)
                            Divider()
                        }
                    }
                    .background(K.surface)
                    legend
                }
            } else if let e = data.error { ErrorStateView(error: e) { Task { await data.reload() } } } else { LoadingView() }
        }
        .query(data, id: ws.id + dayKey(monday), topics: [.schedules, .attendance]) {
            try await app.api.listMembersCalendar(workspaceId: ws.id, from: dayKey(monday), to: dayKey(addDays(monday, 6)), limit: 200).items ?? []
        }
    }

    private func row(_ m: MemberCalendarResponse, _ week: [Date]) -> some View {
        let days = week.map { d in m.days?.first { ($0.date ?? "").hasPrefix(dayKey(d)) } }
        // As in the monthly statistics, only approved shifts count.
        let hours = days.map { d in dayHours(d.map { CalendarDayResponse(date: $0.date, schedule: $0.schedule?.status == "approved" ? $0.schedule : nil, sessions: $0.sessions) }) }
        let total = hours.reduce(DayHours(), +)
        return VStack(spacing: 8) {
            HStack(spacing: 10) {
                AvatarView(name: m.memberName, url: m.memberAvatar, size: 32, profileId: m.memberId)
                Text(m.memberName ?? "").font(.subheadline.weight(.medium)).lineLimit(1)
                Spacer(minLength: 0)
                Mono("\(fmtHours(total.planned)) / \(hoursShort(total.registered))", color: K.ink, size: 13)
            }
            HStack(spacing: 0) {
                ForEach(0..<7, id: \.self) { i in
                    let state = dayState(schedule: days[i]?.schedule, sessions: days[i]?.sessions, date: week[i])
                    let h = state == .extra ? hours[i].actual : hours[i].planned
                    Button { open(week[i]) } label: {
                        VStack(spacing: 4) {
                            Text("\(weekdayShort(week[i])) \(Calendar.current.component(.day, from: week[i]))").font(.caption2).foregroundStyle(K.inkFaint)
                            Circle().fill(state.hue?.vivid ?? K.border).frame(width: 9, height: 9)
                            Text(h > 0 ? hoursShort(h) : hours[i].registered > 0 ? "—" : " ").font(.mono(11)).foregroundStyle(K.inkMuted)
                        }
                        .lineLimit(1).minimumScaleFactor(0.8)
                        .frame(maxWidth: .infinity, minHeight: 48).contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("\(weekdayLabel(apiDow(week[i]))) \(fmtDayMonth(week[i])), \(state.label), \(hoursShort(h))")
                }
            }
        }
        .padding(.horizontal, 16).padding(.vertical, 10)
    }

    private var legend: some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 104), spacing: 8, alignment: .leading)], alignment: .leading, spacing: 6) {
            ForEach([DayState.full, .late, .missed, .pending, .upcoming, .extra], id: \.self) { s in
                HStack(spacing: 4) {
                    Circle().fill(s.hue?.vivid ?? K.border).frame(width: 7, height: 7)
                    Text(s.label).font(.caption2).foregroundStyle(K.inkMuted).lineLimit(1)
                }
            }
        }
        .padding(16)
    }
}

// MARK: Month

private struct TeamMonth: View {
    @Binding var month: Date
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var data = Query<AttendanceStatisticsSummaryResponse>()

    var body: some View {
        VStack(spacing: 0) {
            MonthSwitcher(month: $month)
            if let members = data.data?.members {
                if members.isEmpty { EmptyStateView(text: L("team_no_data"), systemImage: "person.3") } else {
                    VStack(spacing: 0) {
                        ForEach(members, id: \.memberId) { s in
                            row(s)
                            Divider()
                        }
                    }
                    .background(K.surface)
                }
            } else if let e = data.error { ErrorStateView(error: e) { Task { await data.reload() } } } else { LoadingView() }
        }
        .query(data, id: ws.id + monthKey(month), topics: [.schedules, .attendance]) {
            try await app.api.getAttendanceStatistics(workspaceId: ws.id, month: monthKey(month))
        }
    }

    private func row(_ s: AttendanceStatisticsMemberResponse) -> some View {
        let worked = s.attendanceHours ?? 0, planned = s.registeredHours ?? 0
        return HStack(alignment: .top, spacing: 10) {
            AvatarView(name: s.memberName, url: s.memberAvatar, size: 32, profileId: s.memberId)
            VStack(alignment: .leading, spacing: 6) {
                HStack {
                    Text(s.memberName ?? "").font(.subheadline.weight(.medium)).lineLimit(1)
                    Spacer(minLength: 8)
                    Mono("\(fmtHours(worked)) / \(hoursShort(planned))", color: K.ink, size: 13)
                }
                ProgressView(value: planned > 0 ? min(1, worked / planned) : 0).tint(K.green.vivid)
                Text("\(L("cal_stats_late_days")) \(s.lateDays ?? 0) · \(L("cal_stats_early_days")) \(s.earlyLeaveDays ?? 0) · \(L("cal_stats_task_hours")) \(hoursShort(s.estimatedTaskHours))")
                    .font(.caption).foregroundStyle(K.inkFaint)
            }
        }
        .padding(.horizontal, 16).padding(.vertical, 10)
    }
}
