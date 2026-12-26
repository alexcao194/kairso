import SwiftUI

/// One work shift as hours/minutes of the day.
struct Shift: Hashable {
    var start: DateComponents
    var end: DateComponents
    var label: String { String(format: "%02d:%02d–%02d:%02d", start.hour ?? 0, start.minute ?? 0, end.hour ?? 0, end.minute ?? 0) }
}

private func weekdayLabel(_ dow: Int) -> String { L("weekday_\(dow)") }
/// Calendar weekday 1 (Sunday)…7 → API 0 (Sunday)…6.
private func apiDow(_ d: Date) -> Int { Calendar.current.component(.weekday, from: d) - 1 }

private func at(_ day: Date, _ c: DateComponents) -> Date {
    Calendar.current.date(bySettingHour: c.hour ?? 0, minute: c.minute ?? 0, second: 0, of: day)!
}

private func shifts(from week: WorkWeekResponse?, dow: Int) -> [Shift] {
    (week?.days?.first { $0.dayOfWeek == dow }?.sessions ?? []).compactMap { s in
        func parse(_ t: String?) -> DateComponents? {
            let p = (t ?? "").prefix(5).split(separator: ":").compactMap { Int($0) }
            return p.count == 2 ? DateComponents(hour: p[0], minute: p[1]) : nil
        }
        guard let a = parse(s.startTime), let b = parse(s.endTime) else { return nil }
        return Shift(start: a, end: b)
    }
}

private func mondayOf(_ d: Date) -> Date {
    var cal = Calendar(identifier: .iso8601)
    cal.timeZone = .current
    return cal.date(from: cal.dateComponents([.yearForWeekOfYear, .weekOfYear], from: d))!
}

private struct WeekSwitcher: View {
    @Binding var monday: Date
    var body: some View {
        HStack {
            Button { monday = Calendar.current.date(byAdding: .day, value: -7, to: monday)! } label: { Image(systemName: "chevron.left").frame(width: 44, height: 36).contentShape(Rectangle()) }
            Spacer()
            Text("\(fmtDayMonth(monday)) – \(fmtDate(Calendar.current.date(byAdding: .day, value: 6, to: monday)!))").font(.headline)
            Spacer()
            Button { monday = Calendar.current.date(byAdding: .day, value: 7, to: monday)! } label: { Image(systemName: "chevron.right").frame(width: 44, height: 36).contentShape(Rectangle()) }
        }
        // Inside a List row, default-style buttons all fire on any tap: "back" and "forward" cancelled
        // each other out and next week could not be opened.
        .buttonStyle(.borderless)
        .padding(.horizontal, 16).padding(.vertical, 8)
    }
}

/// Start and end time in one sheet.
struct ShiftSheet: View {
    let onPick: (Shift) -> Void
    @State private var start = Calendar.current.date(bySettingHour: 8, minute: 0, second: 0, of: Date())!
    @State private var end = Calendar.current.date(bySettingHour: 17, minute: 30, second: 0, of: Date())!
    @Environment(\.dismiss) private var dismiss
    var body: some View {
        KNavStack {
            Form {
                DatePicker(L("common_start"), selection: $start, displayedComponents: .hourAndMinute)
                DatePicker(L("common_end"), selection: $end, displayedComponents: .hourAndMinute)
            }
            .navigationTitle(L("cal_add_session")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_add")) {
                        let c = Calendar.current
                        onPick(Shift(start: c.dateComponents([.hour, .minute], from: start), end: c.dateComponents([.hour, .minute], from: end)))
                        dismiss()
                    }
                    .disabled(end <= start)
                }
            }
        }
        .kDetents(.medium)
    }
}

// MARK: My schedule

struct ScheduleTab: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @State private var monday = mondayOf(Date())
    @StateObject private var data = Query<([WorkScheduleDayResponse], WorkWeekResponse?, WorkWeekResponse?)>()
    @State private var edits: [Date: [Shift]] = [:]
    @State private var weekNote = ""
    @State private var adding: Date?
    @State private var defaultWeek = false
    @State private var busy = false

    var body: some View {
        let week = (0..<7).map { Calendar.current.date(byAdding: .day, value: $0, to: monday)! }
        let statusByDay = Dictionary((data.data?.0 ?? []).map { (String(($0.date ?? "").prefix(10)), $0.status?.rawValue) }, uniquingKeysWith: { a, _ in a })
        List {
            Section {
                WeekSwitcher(monday: $monday).listRowInsets(EdgeInsets())
                Text(L("cal_register_hint")).font(.caption).foregroundStyle(K.inkFaint)
                // One button per row: two buttons in one List row wrap badly and both fire on a tap.
                Button {
                    // Own default week, or the company's when the member hasn't set one.
                    let own = data.data?.1
                    let def = (own?.days ?? []).contains { !($0.sessions ?? []).isEmpty } ? own : data.data?.2
                    for d in week { edits[d] = shifts(from: def, dow: apiDow(d)) }
                } label: {
                    Label(L("cal_use_default_week"), systemImage: "arrow.down.doc")
                }
                Button { defaultWeek = true } label: {
                    Label(L("cal_default_week"), systemImage: "calendar.badge.clock")
                }
            }
            if data.data == nil { LoadingView() }
            ForEach(week, id: \.self) { d in
                Section {
                    ForEach(edits[d] ?? [], id: \.self) { s in
                        HStack { Mono(s.label, color: K.ink, size: 14); Spacer() }
                            .swipeActions { Button(L("common_delete"), role: .destructive) { edits[d]?.removeAll { $0 == s } } }
                    }
                    Button { adding = d } label: { Label(L("cal_add_session"), systemImage: "plus") }
                } header: {
                    HStack {
                        Text("\(weekdayLabel(apiDow(d))) · \(fmtDayMonth(d))")
                        Spacer()
                        if let st = statusByDay[dayKey(d)] ?? nil { Pill(text: approvalLabel(st), hue: K.approval(st)) }
                    }
                }
            }
            Section {
                KMultiField(L("cal_week_note"), text: $weekNote)
                Button {
                    busy = true
                    Task {
                        await app.run(success: L("common_saved")) {
                            _ = try await app.api.saveMyWorkSchedules(workspaceId: ws.id, body: UpsertWorkSchedulesRequest(
                                schedules: week.map { d in
                                    UpsertWorkScheduleRequest(date: dayKey(d), sessions: (edits[d] ?? []).map { WorkScheduleSessionRequest(endAt: isoString(at(d, $0.end)), startAt: isoString(at(d, $0.start))) })
                                },
                                weekNote: weekNote.isEmpty ? nil : weekNote))
                            app.realtime.invalidate(.schedules)
                            await data.reload()
                        }
                        busy = false
                    }
                } label: { Text(L("cal_register_week")).frame(maxWidth: .infinity) }
                .primaryAction().disabled(busy)
                .listRowInsets(EdgeInsets()).listRowBackground(Color.clear)
            }
        }
        .query(data, id: dayKey(monday), topics: [.schedules]) {
            async let days = app.api.listMyWorkSchedules(workspaceId: ws.id, from: dayKey(monday), to: dayKey(Calendar.current.date(byAdding: .day, value: 6, to: monday)!), limit: 50).items ?? []
            async let def = try? await app.api.getMyWorkWeek(workspaceId: ws.id)
            async let company = try? await app.api.getWorkWeek(workspaceId: ws.id)
            return try await (days, def ?? nil, company ?? nil)
        }
        // By date, not by count: two fully registered weeks have the same count, so the second one
        // stayed empty on screen and registering it again wiped it.
        .onValueChange(of: data.data?.0.compactMap(\.date)) { _ in fill() }
        .onAppear { fill() }
        .sheet(item: Binding(get: { adding.map { SheetID(dayKey($0)) } }, set: { if $0 == nil { adding = nil } })) { _ in
            ShiftSheet { s in if let d = adding { edits[d, default: []].append(s) } }
        }
        .sheet(isPresented: $defaultWeek) {
            WorkWeekEditor(title: L("cal_default_week"), load: { try await app.api.getMyWorkWeek(workspaceId: ws.id) }, save: {
                _ = try await app.api.setMyWorkWeek(workspaceId: ws.id, body: $0)
                app.realtime.invalidate(.schedules)
            })
        }
    }

    private func fill() {
        guard let days = data.data?.0 else { return }
        edits = [:]
        for d in days {
            guard let date = parseDay(d.date) else { continue }
            edits[date] = (d.sessions ?? []).compactMap { s in
                guard let a = parseDate(s.startAt), let b = parseDate(s.endAt) else { return nil }
                let c = Calendar.current
                return Shift(start: c.dateComponents([.hour, .minute], from: a), end: c.dateComponents([.hour, .minute], from: b))
            }
        }
        weekNote = days.compactMap(\.weekNote).first ?? ""
    }
}

/// Edit a default work week (the user's own or the workspace's).
struct WorkWeekEditor: View {
    let title: String
    let load: () async throws -> WorkWeekResponse
    let save: (UpsertWorkWeekRequest) async throws -> Void
    @EnvironmentObject private var app: AppModel
    @Environment(\.dismiss) private var dismiss
    @State private var edits: [Int: [Shift]] = [:]
    @State private var adding: Int?

    var body: some View {
        KNavStack {
            List {
                ForEach([1, 2, 3, 4, 5, 6, 0], id: \.self) { dow in
                    Section(weekdayLabel(dow)) {
                        ForEach(edits[dow] ?? [], id: \.self) { s in
                            Mono(s.label, color: K.ink, size: 14)
                                .swipeActions { Button(L("common_delete"), role: .destructive) { edits[dow]?.removeAll { $0 == s } } }
                        }
                        Button { adding = dow } label: { Label(L("cal_add_session"), systemImage: "plus") }
                    }
                }
            }
            .navigationTitle(title).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_save")) {
                        Task {
                            let ok = await app.run {
                                try await save(UpsertWorkWeekRequest(days: (0...6).map { dow in
                                    WorkWeekDayRequest(dayOfWeek: dow, sessions: (edits[dow] ?? []).map {
                                        WorkWeekSessionRequest(endTime: String(format: "%02d:%02d", $0.end.hour ?? 0, $0.end.minute ?? 0),
                                                               startTime: String(format: "%02d:%02d", $0.start.hour ?? 0, $0.start.minute ?? 0))
                                    })
                                }))
                            }
                            if ok { dismiss() }
                        }
                    }
                }
            }
            .task {
                if let w = try? await load() { for d in 0...6 { edits[d] = shifts(from: w, dow: d) } }
            }
            .sheet(item: Binding(get: { adding.map { SheetID("\($0)") } }, set: { if $0 == nil { adding = nil } })) { _ in
                ShiftSheet { s in if let d = adding { edits[d, default: []].append(s) } }
            }
        }
    }
}

// MARK: Correction requests

struct RequestsTab: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var data = Query<([AttendanceCorrectionRequestResponse], [AttendanceCorrectionRequestResponse])>()
    @State private var creating = false

    var body: some View {
        let canReview = ws.isAdmin || ws.can("attendance.manage")
        List {
            Button { creating = true } label: { Label(L("cal_correction_new"), systemImage: "plus") }
            if case let (mine, pending)? = data.data {
                if canReview, !pending.isEmpty {
                    Section(L("cal_to_review")) {
                        ForEach(pending, id: \.id) { r in
                            VStack(alignment: .leading, spacing: 6) {
                                HStack { AvatarView(name: r.memberName, url: r.memberAvatar, size: 30, profileId: r.memberId); Text(r.memberName ?? "").font(.headline) }
                                Text("\(fmtDateTime(r.checkInAt)) → \(r.checkOutAt.map { fmtTime($0) } ?? "—")").font(.subheadline)
                                if let reason = r.reason { Text(reason).font(.caption).foregroundStyle(K.inkMuted) }
                                HStack {
                                    Button(L("common_approve")) { act { _ = try await app.api.approveCheckRequest(workspaceId: ws.id, requestId: r.id ?? "") } }.buttonStyle(.borderedProminent)
                                    Button(L("common_reject"), role: .destructive) { act { _ = try await app.api.rejectCheckRequest(workspaceId: ws.id, requestId: r.id ?? "") } }.buttonStyle(.bordered)
                                }
                            }
                        }
                    }
                }
                Section(L("cal_my_requests")) {
                    if mine.isEmpty { Text(L("cal_no_requests")).foregroundStyle(K.inkFaint) }
                    ForEach(mine, id: \.id) { r in
                        HStack {
                            VStack(alignment: .leading) {
                                Text("\(fmtDateTime(r.checkInAt)) → \(r.checkOutAt.map { fmtTime($0) } ?? "—")")
                                Text([r.reason, r.decidedByName.map { L("common_by", $0) }].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                            }
                            Spacer()
                            Pill(text: approvalLabel(r.status?.rawValue), hue: K.approval(r.status?.rawValue))
                        }
                    }
                }
            } else { LoadingView() }
        }
        .refreshable { await data.reload() }
        .query(data, id: ws.id, topics: [.attendance]) {
            async let mine = app.api.listMyCheckRequests(workspaceId: ws.id, limit: 50).items ?? []
            async let pending = canReview ? ((try? await app.api.listCheckRequests(workspaceId: ws.id, status: "pending", limit: 100).items) ?? []) : []
            return try await (mine, pending)
        }
        .sheet(isPresented: $creating) { CorrectionSheet { act($0) } }
    }

    private func act(_ block: @escaping () async throws -> Void) {
        Task { await app.run { try await block(); await data.reload() } }
    }
}

private struct CorrectionSheet: View {
    let submit: (@escaping () async throws -> Void) -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @Environment(\.dismiss) private var dismiss
    // One day plus two clock times: two separate date-time pickers let the check-out land on
    // another day (or later today, i.e. in the future), which the server rejects.
    @State private var day = Calendar.current.startOfDay(for: Date())
    @State private var inTime = Calendar.current.date(bySettingHour: 8, minute: 0, second: 0, of: Date())!
    @State private var hasOut = true
    @State private var outTime = Calendar.current.date(bySettingHour: 17, minute: 30, second: 0, of: Date())!
    @State private var reason = ""

    private func on(_ time: Date) -> Date {
        let c = Calendar.current.dateComponents([.hour, .minute], from: time)
        return Calendar.current.date(bySettingHour: c.hour ?? 0, minute: c.minute ?? 0, second: 0, of: day)!
    }
    private var checkIn: Date { on(inTime) }
    private var checkOut: Date { on(outTime) }
    private var problem: String? {
        if checkIn > Date() || (hasOut && checkOut > Date()) { return L("cal_correction_err_future") }
        if hasOut && checkOut <= checkIn { return L("cal_correction_err_order") }
        return nil
    }

    var body: some View {
        KNavStack {
            Form {
                DatePicker(L("common_date"), selection: $day, in: ...Date(), displayedComponents: .date)
                DatePicker(L("cal_correction_in"), selection: $inTime, displayedComponents: .hourAndMinute)
                Toggle(L("cal_correction_out"), isOn: $hasOut)
                if hasOut { DatePicker(L("cal_correction_out"), selection: $outTime, displayedComponents: .hourAndMinute) }
                KMultiField(L("cal_correction_reason"), text: $reason, lines: 3...6)
                if let problem { Text(problem).font(.footnote).foregroundStyle(K.danger) }
            }
            .navigationTitle(L("cal_correction_new")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_send")) {
                        let body = SubmitAttendanceCorrectionRequest(checkInAt: isoString(checkIn), checkOutAt: hasOut ? isoString(checkOut) : nil, reason: reason)
                        submit { _ = try await app.api.createCheckRequest(workspaceId: ws.id, body: body) }
                        dismiss()
                    }
                    .disabled(reason.trimmingCharacters(in: .whitespaces).isEmpty || problem != nil)
                }
            }
        }
    }
}

// MARK: Daily reports

struct ReportsTab: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var data = Query<([DailyReportResponse], [DailyReportResponse])>()
    @State private var done = ""
    @State private var doing = ""
    @State private var issues = ""

    var body: some View {
        let today = dayKey(Date())
        List {
            Section(L("cal_daily_report") + " · " + fmtDate(Date())) {
                KMultiField(L("cal_report_done"), text: $done, lines: 3...8)
                KMultiField(L("cal_report_in_progress"), text: $doing, lines: 2...6)
                KMultiField(L("cal_report_issues"), text: $issues, lines: 2...6)
                Button(L("common_save")) {
                    Task { await app.run(success: L("common_saved")) {
                        _ = try await app.api.saveMyDailyReport(workspaceId: ws.id, body: UpsertDailyReportRequest(date: today, done: done, inProgress: doing, issues: issues))
                        await data.reload()
                    } }
                }
            }
            if case let (mine, team)? = data.data {
                if !team.isEmpty { Section(L("cal_tab_team")) { ForEach(team, id: \.id) { ReportRow(r: $0, showMember: true) } } }
                Section(L("cal_tab_reports")) {
                    let past = mine.filter { !($0.date ?? "").hasPrefix(today) }
                    if past.isEmpty { Text(L("cal_report_empty")).foregroundStyle(K.inkFaint) }
                    ForEach(past, id: \.id) { ReportRow(r: $0, showMember: false) }
                }
            }
        }
        .query(data, id: ws.id, topics: [.attendance]) {
            let from = dayKey(Calendar.current.date(byAdding: .day, value: -30, to: Date())!)
            async let mine = app.api.listMyDailyReports(workspaceId: ws.id, from: from, to: today, limit: 40).items ?? []
            async let team = ws.isAdmin ? ((try? await app.api.listDailyReports(workspaceId: ws.id, from: today, to: today, limit: 100).items) ?? []) : []
            return try await (mine, team)
        }
        .onValueChange(of: data.data?.0.count) { _ in
            if let r = data.data?.0.first(where: { ($0.date ?? "").hasPrefix(today) }) { done = r.done ?? ""; doing = r.inProgress ?? ""; issues = r.issues ?? "" }
        }
    }
}

private struct ReportRow: View {
    let r: DailyReportResponse
    let showMember: Bool
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                if showMember { AvatarView(name: r.memberName, url: r.memberAvatar, size: 24, profileId: r.memberId); Text(r.memberName ?? "").font(.subheadline.weight(.semibold)) }
                Spacer()
                Mono(fmtDate(r.date))
            }
            ForEach([("cal_report_done", r.done), ("cal_report_in_progress", r.inProgress), ("cal_report_issues", r.issues)], id: \.0) { key, value in
                if let value, !value.isEmpty {
                    Text(L(key)).font(.caption.weight(.medium)).foregroundStyle(K.inkFaint)
                    Text(value).font(.subheadline)
                }
            }
        }
    }
}

// MARK: Team (admins)

struct TeamTab: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @State private var monday = mondayOf(Date())
    @StateObject private var data = Query<([WorkScheduleDayResponse], [MemberCalendarResponse], AttendanceStatisticsSummaryResponse?)>()

    var body: some View {
        List {
            if case let (pending, cal, stats)? = data.data {
                let byMember = Dictionary(grouping: pending) { $0.memberId ?? "" }
                Section(L("cal_pending_schedules")) {
                    if byMember.isEmpty { Text(L("cal_no_requests")).foregroundStyle(K.inkFaint) }
                    ForEach(Array(byMember.keys).sorted(), id: \.self) { mid in
                        let days = byMember[mid] ?? []
                        VStack(alignment: .leading, spacing: 6) {
                            HStack { AvatarView(name: days.first?.memberName, url: days.first?.memberAvatar, size: 30, profileId: mid); Text(days.first?.memberName ?? "").font(.headline) }
                            Text(days.map { fmtDayMonth($0.date) }.joined(separator: ", ")).font(.caption).foregroundStyle(K.inkFaint)
                            HStack {
                                Button(L("cal_approve_all")) { act { _ = try await app.api.approveAllWorkSchedules(workspaceId: ws.id, memberId: mid) } }.buttonStyle(.borderedProminent)
                                Button(L("common_reject"), role: .destructive) {
                                    act { _ = try await app.api.rejectWorkSchedules(workspaceId: ws.id, memberId: mid, body: UpdateWorkScheduleStatusRequest(dayIds: days.compactMap(\.id))) }
                                }.buttonStyle(.bordered)
                            }
                        }
                    }
                }
                Section {
                    WeekSwitcher(monday: $monday).listRowInsets(EdgeInsets())
                    if cal.isEmpty { Text(L("cal_team_empty")).foregroundStyle(K.inkFaint) }
                    ForEach(cal, id: \.memberId) { m in
                        HStack {
                            AvatarView(name: m.memberName, url: m.memberAvatar, size: 28, profileId: m.memberId)
                            Text(m.memberName ?? "").lineLimit(1)
                            Spacer()
                            ForEach(0..<7, id: \.self) { i in
                                let date = Calendar.current.date(byAdding: .day, value: i, to: monday)!
                                let day = m.days?.first { ($0.date ?? "").hasPrefix(dayKey(date)) }
                                Circle().fill(dayState(schedule: day?.schedule, sessions: day?.sessions, date: date).hue?.vivid ?? K.border).frame(width: 12, height: 12)
                            }
                        }
                    }
                } header: { Text(L("common_week")) }
                if let members = stats?.members {
                    Section(L("cal_stats_title")) {
                        ForEach(members, id: \.memberId) { s in
                            HStack {
                                AvatarView(name: s.memberName, url: s.memberAvatar, size: 28, profileId: s.memberId)
                                VStack(alignment: .leading) {
                                    Text(s.memberName ?? "")
                                    Text("\(L("cal_stats_hours")) \(fmtHours(s.attendanceHours))/\(fmtHours(s.registeredHours))h · \(L("cal_stats_late_days")) \(s.lateDays ?? 0) · \(L("cal_stats_early_days")) \(s.earlyLeaveDays ?? 0)")
                                        .font(.caption).foregroundStyle(K.inkFaint)
                                }
                            }
                        }
                    }
                }
            } else { LoadingView() }
        }
        .refreshable { await data.reload() }
        .query(data, id: dayKey(monday), topics: [.schedules, .attendance]) {
            async let pending = (try? await app.api.listPendingWorkSchedules(workspaceId: ws.id, status: "pending", limit: 200).items) ?? []
            async let cal = (try? await app.api.listMembersCalendar(workspaceId: ws.id, from: dayKey(monday), to: dayKey(Calendar.current.date(byAdding: .day, value: 6, to: monday)!), limit: 200).items) ?? []
            async let stats = try? await app.api.getAttendanceStatistics(workspaceId: ws.id, month: monthKey(monday))
            return await (pending, cal, stats ?? nil)
        }
    }

    private func act(_ block: @escaping () async throws -> Void) {
        Task { await app.run { try await block(); await data.reload() } }
    }
}

// MARK: Late arrivals

struct LateTab: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var list = Query<[LateLogResponse]>()
    @State private var creating = false

    var body: some View {
        List {
            if ws.isAdmin || ws.can("performance.manage") { Button { creating = true } label: { Label(L("cal_late_new"), systemImage: "plus") } }
            if let l = list.data {
                if l.isEmpty { Text(L("cal_late_empty")).foregroundStyle(K.inkFaint) }
                ForEach(l, id: \.id) { log in
                    HStack(alignment: .top) {
                        AvatarView(name: log.lateUser?.name, url: log.lateUser?.avatar, size: 32, profileId: log.lateUser?.id)
                        VStack(alignment: .leading) {
                            Text(log.lateUser?.name ?? "")
                            Text([fmtDateTime(log.lateTime), log.content, log.estimate.map { hoursShort($0) }, log.creator?.name.map { L("common_by", $0) }].compactMap { $0 }.joined(separator: " · "))
                                .font(.caption).foregroundStyle(K.inkFaint)
                        }
                    }
                    .swipeActions {
                        if ws.isAdmin { Button(L("common_delete"), role: .destructive) { Task { await app.run { try await app.api.deleteLateLog(lateLogId: log.id ?? ""); await list.reload() } } } }
                    }
                }
            } else { LoadingView() }
        }
        .refreshable { await list.reload() }
        .query(list, id: ws.id, topics: [.performance]) { try await app.api.listLateLogs(workspaceId: ws.id, limit: 100).items ?? [] }
        .sheet(isPresented: $creating) { LateSheet { Task { await list.reload() } } }
    }
}

private struct LateSheet: View {
    let onDone: () -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @Environment(\.dismiss) private var dismiss
    @State private var who: (String, String)?
    @State private var picking = false
    @State private var time = Calendar.current.date(bySettingHour: 8, minute: 30, second: 0, of: Date())!
    @State private var content = ""
    @State private var estimate = ""
    var body: some View {
        KNavStack {
            Form {
                Button { picking = true } label: { KLabeled(L("cal_late_who"), value: who?.1 ?? "—") }
                DatePicker(L("cal_late_time"), selection: $time)
                KMultiField(L("common_content") + " *", text: $content)
                TextField(L("cal_late_estimate"), text: $estimate).keyboardType(.decimalPad)
            }
            .navigationTitle(L("cal_late_new")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_save")) {
                        guard let who else { return }
                        Task {
                            let ok = await app.run {
                                _ = try await app.api.createLateLog(workspaceId: ws.id, body: CreateLateLogRequest(content: content.trimmingCharacters(in: .whitespacesAndNewlines), estimate: parseDecimal(estimate), lateTime: isoString(time), lateUserId: who.0))
                                onDone()
                            }
                            if ok { dismiss() }
                        }
                    }
                    .disabled(who == nil || content.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
            .sheet(isPresented: $picking) { MemberPicker(title: L("cal_late_who")) { who = ($0, $1) } }
            .onAppear { if who == nil, let me = ws.me, let id = me.id { who = (id, me.name ?? "") } }
        }
    }
}
