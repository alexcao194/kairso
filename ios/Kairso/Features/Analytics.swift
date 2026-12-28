import SwiftUI

struct MonthSwitcher: View {
    @Binding var month: Date
    var body: some View {
        HStack {
            Button { month = Calendar.current.date(byAdding: .month, value: -1, to: month)! } label: { Image(systemName: "chevron.left") }
            Spacer()
            Text(month.formatted(.dateTime.month(.twoDigits).year())).font(.headline)
            Spacer()
            Button { month = Calendar.current.date(byAdding: .month, value: 1, to: month)! } label: { Image(systemName: "chevron.right") }
                .disabled(monthKey(month) >= monthKey(Date()))
        }
        // Also used inside a List row, where default-style buttons would both fire on one tap.
        .buttonStyle(.borderless)
        .padding(.horizontal, 16).padding(.vertical, 8)
    }
}

func startOfMonth(_ d: Date) -> Date { Calendar.current.date(from: Calendar.current.dateComponents([.year, .month], from: d))! }

extension KPIMemberResponse: Identifiable { var id: String { memberId ?? "" } }

struct AnalyticsView: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @State private var picked: String
    @State private var month = startOfMonth(Date())
    @State private var share: SharedFile?

    init(initialTab: String = "kpi") { _picked = State(initialValue: initialTab) }

    /// The KPI tabs are only there when the workspace uses KPI.
    private var tab: String { !ws.kpiOn && ["kpi", "sheets"].contains(picked) ? "tasks" : picked }

    var body: some View {
        VStack(spacing: 0) {
            Picker("", selection: Binding(get: { tab }, set: { picked = $0 })) {
                if ws.kpiOn {
                    Text(L("analytics_tab_kpi")).tag("kpi")
                    Text(L("analytics_tab_sheets")).tag("sheets")
                }
                Text(L("analytics_tab_tasks")).tag("tasks")
                Text(L("analytics_tab_attendance")).tag("attendance")
            }
            .pickerStyle(.segmented).padding(12)
            MonthSwitcher(month: $month)
            Group {
                switch tab {
                case "sheets": KpiSheetsTab(month: monthKey(month))
                case "tasks": TaskStatsTab(month: month)
                case "attendance": AttendanceStatsTab(month: month)
                default: KpiTab(month: month)
                }
            }
            .frame(maxHeight: .infinity)
        }
        .background(K.bg)
        .navigationTitle(L("analytics_title"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if tab == "sheets" {
                ToolbarItem(placement: .primaryAction) {
                    Button {
                        Task { await app.run {
                            let data = try await app.api.exportKpiPdf(workspaceId: ws.id, month: monthKey(month))
                            share = SharedFile(url: try app.exportFile(data, name: "\(L("file_kpi"))-\(monthKey(month)).pdf"))
                        } }
                    } label: { Image(systemName: "square.and.arrow.down") }.accessibilityLabel(L("common_export_pdf"))
                }
            } else if ws.isAdmin && ws.kpiOn {
                ToolbarItem(placement: .primaryAction) {
                    Button {
                        Task { await app.run {
                            let data = try await app.api.exportKpi(workspaceId: ws.id, month: monthKey(month))
                            share = SharedFile(url: try app.exportFile(data, name: "\(L("file_kpi"))-\(monthKey(month)).xlsx"))
                        } }
                    } label: { Image(systemName: "square.and.arrow.down") }.accessibilityLabel(L("common_export_excel"))
                }
            }
        }
        .sheet(item: $share) { ShareSheet(items: [$0.url]) }
    }
}

private struct KpiTab: View {
    let month: Date
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @StateObject private var mine = Query<KPIMemberResponse?>()
    @StateObject private var team = Query<[KPIMemberResponse]>()
    @State private var scoring: KPIMemberResponse?

    var body: some View {
        List {
            Section(L("analytics_my_kpi")) {
                if let k = mine.data ?? nil { KpiCard(k: k) } else if mine.data != nil { Text(L("analytics_no_data")).foregroundStyle(K.inkFaint) } else { ProgressView() }
            }
            if let members = team.data, !members.isEmpty {
                Section(L("analytics_team_kpi")) {
                    ForEach(members.sorted { ($0.totalKpi ?? 0) > ($1.totalKpi ?? 0) }) { m in
                        Button { router.go(.member(m.memberId ?? "")) } label: {
                            HStack(spacing: 10) {
                                AvatarView(name: m.memberName, url: m.memberAvatar, size: 32, profileId: m.memberId)
                                VStack(alignment: .leading) {
                                    Text(m.memberName ?? "").foregroundStyle(K.ink)
                                    Text("\(L("kpi_progress")) \(fmtNumber(m.progress?.kpi)) · \(L("kpi_quality")) \(fmtNumber(m.quality?.kpi)) · \(L("kpi_attitude")) \(fmtNumber(m.attitude?.kpi))")
                                        .font(.caption).foregroundStyle(K.inkFaint)
                                }
                                Spacer()
                                Text(fmtNumber(m.totalKpi)).font(.title3.bold()).foregroundStyle(K.accentInk)
                            }
                        }
                        .swipeActions { Button(L("kpi_set_attitude")) { scoring = m } }
                        .contextMenu { Button(L("kpi_set_attitude")) { scoring = m } }
                    }
                }
            }
        }
        .query(mine, id: monthKey(month), topics: [.performance]) { try? await app.api.getMyKpi(workspaceId: ws.id, month: monthKey(month)) }
        .query(team, id: monthKey(month), topics: [.performance]) { ws.isAdmin ? ((try? await app.api.getKpi(workspaceId: ws.id, month: monthKey(month))) ?? []) : [] }
        .sheet(item: $scoring) { m in
            FormSheet(title: L("kpi_set_attitude") + " · " + (m.memberName ?? ""), fields: [
                FieldSpec(id: "score", label: L("kpi_score"), initial: m.attitude?.score.map { fmtNumber($0) } ?? "", keyboard: .decimalPad, required: true),
                FieldSpec(id: "comment", label: L("kpi_comment"), initial: m.attitude?.comment ?? "", multiline: true),
            ]) { v in
                Task { await app.run {
                    _ = try await app.api.setAttitude(workspaceId: ws.id, body: SetAttitudeRequest(comment: v["comment"], memberId: m.memberId, month: monthKey(month), score: parseDecimal(v["score"] ?? "")))
                    await team.reload()
                } }
            }
        }
    }
}

struct KpiCard: View {
    let k: KPIMemberResponse
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack { Text(L("kpi_total")).font(.headline); Spacer(); Text(fmtNumber(k.totalKpi)).font(.title2.bold()).foregroundStyle(K.accentInk) }
            ForEach([("kpi_progress", k.progress?.kpi), ("kpi_quality", k.quality?.kpi), ("kpi_punctuality", k.punctuality?.kpi),
                     ("kpi_initiative", k.initiative?.kpi), ("kpi_customer", k.customer?.kpi), ("kpi_attitude", k.attitude?.kpi)], id: \.0) { key, value in
                HStack {
                    Text(L(key)).font(.subheadline).frame(width: 110, alignment: .leading)
                    ProgressView(value: min(max((value ?? 0) / 100, 0), 1)).tint(K.chart1)
                    Mono(fmtNumber(value), color: K.ink).frame(width: 44, alignment: .trailing)
                }
            }
        }
        .padding(.vertical, 6)
    }
}

private struct TaskStatsTab: View {
    let month: Date
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var stats = Query<(TaskStatsTotalsResponse?, [TaskStatsMemberResponse])>()
    var body: some View {
        ScrollView {
            QueryView(query: stats) { s in StatsBody(totals: s.0, members: s.1) }
        }
        .query(stats, id: monthKey(month), topics: [.tasks]) {
            if ws.isAdmin {
                let r = try await app.api.getTaskStatistics(workspaceId: ws.id, month: monthKey(month))
                return (r.totals, r.members ?? [])
            }
            let m = try await app.api.getMyTaskStatistics(workspaceId: ws.id, month: monthKey(month))
            return (TaskStatsTotalsResponse(backlog: m.backlog, canceled: m.canceled, done: m.done, inProgress: m.inProgress, review: m.review, todo: m.todo,
                                            totalBug: m.totalBug, totalEstimation: m.totalEstimation, totalLate: m.totalLate, totalOverdue: m.totalOverdue, totalTasks: m.totalTasks), [])
        }
    }
}

private struct AttendanceStatsTab: View {
    let month: Date
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var rows = Query<[AttendanceStatisticsMemberResponse]>()
    var body: some View {
        List {
            if let list = rows.data {
                if list.isEmpty { Text(L("analytics_no_data")).foregroundStyle(K.inkFaint) }
                ForEach(list, id: \.memberId) { s in
                    HStack(spacing: 10) {
                        AvatarView(name: s.memberName, url: s.memberAvatar, size: 32, profileId: s.memberId)
                        VStack(alignment: .leading) {
                            Text(s.memberName ?? "")
                            Text("\(L("cal_stats_hours")) \(fmtHours(s.attendanceHours))/\(fmtHours(s.registeredHours))h · \(L("cal_stats_late_days")) \(s.lateDays ?? 0) · \(L("cal_stats_early_days")) \(s.earlyLeaveDays ?? 0)")
                                .font(.caption).foregroundStyle(K.inkFaint)
                        }
                    }
                }
            } else { LoadingView() }
        }
        .query(rows, id: monthKey(month), topics: [.attendance]) {
            if ws.isAdmin || ws.can("attendance.view_all") {
                return try await app.api.getAttendanceStatistics(workspaceId: ws.id, month: monthKey(month)).members ?? []
            }
            let m = try await app.api.getMyAttendanceStatistics(workspaceId: ws.id, month: monthKey(month))
            return [AttendanceStatisticsMemberResponse(attendanceHours: m.attendanceHours, earlyLeaveDays: m.earlyLeaveDays, lateDays: m.lateDays,
                                                       memberAvatar: m.memberAvatar, memberId: m.memberId, memberName: m.memberName, registeredHours: m.registeredHours)]
        }
    }
}

struct MemberBreakdownView: View {
    let memberId: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @State private var month = startOfMonth(Date())
    @StateObject private var data = Query<MemberTaskBreakdownResponse>()
    @StateObject private var kpi = Query<KPIMemberResponse?>()

    var body: some View {
        List {
            MonthSwitcher(month: $month).listRowInsets(EdgeInsets())
            if let k = kpi.data ?? nil { Section { KpiCard(k: k) } }
            if let b = data.data {
                brief(L("analytics_bug_tasks"), b.bugTasks ?? [])
                brief(L("analytics_late_tasks"), b.completedLateTasks ?? [])
                brief(L("analytics_overdue_tasks"), b.overdueTasks ?? [])
                brief(L("analytics_rework_tasks"), b.reworkTasks ?? [])
            } else if let e = data.error { ErrorStateView(error: e) } else { LoadingView() }
        }
        .navigationTitle((kpi.data ?? nil)?.memberName ?? L("analytics_breakdown"))
        .navigationBarTitleDisplayMode(.inline)
        .query(data, id: "\(memberId)-\(monthKey(month))", topics: [.tasks]) { try await app.api.getMemberBreakdown(workspaceId: ws.id, memberId: memberId, month: monthKey(month)) }
        .query(kpi, id: "\(memberId)-\(monthKey(month))-\(ws.kpiOn)") { !ws.kpiOn ? nil : try? await app.api.getKpi(workspaceId: ws.id, month: monthKey(month), memberId: memberId).first }
    }

    private func brief(_ title: String, _ tasks: [MemberTaskBrief]) -> some View {
        Section {
            ForEach(tasks, id: \.id) { t in
                Button { router.go(.task(t.id ?? "")) } label: {
                    HStack {
                        VStack(alignment: .leading) {
                            Text(t.title ?? "").foregroundStyle(K.ink)
                            Text([t.code, t.projectName, TaskStatus(rawValue: t.status ?? "backlog").label, fmtDate(t.endDate)].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                        }
                        Spacer()
                        PriorityTag(level: priorityLevel(t.priority))
                    }
                }
            }
        } header: { HStack { Text(title); CountBadge(count: tasks.count) } }
    }
}
