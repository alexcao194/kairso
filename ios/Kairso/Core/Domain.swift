import Foundation
import SwiftUI

// MARK: Tasks

let taskStatuses: [TaskStatus] = [.backlog, .todo, .inProgress, .review, .done, .canceled]

extension TaskStatus {
    var isClosed: Bool { self == .done || self == .canceled }
    var labelKey: String {
        switch self {
        case .todo: return "status_todo"
        case .inProgress: return "status_in_progress"
        case .review: return "status_review"
        case .done: return "status_done"
        case .canceled: return "status_canceled"
        default: return "status_backlog"
        }
    }
    var label: String { L(labelKey) }
}

/// API priority (4 = urgent … 1 = low, 0/nil = none) → UI level 0..3 (P0..P3).
func priorityLevel(_ api: Int?) -> Int? {
    guard let api, api >= 1 else { return nil }
    return api >= 4 ? 0 : 4 - api
}

func priorityToAPI(_ level: Int?) -> Int { level.map { 4 - $0 } ?? 0 }
let priorityLevels = [0, 1, 2, 3]
func priorityLabel(_ level: Int?) -> String { level.map { L("priority_\($0)") } ?? L("priority_none") }

extension TaskResponse {
    var isOverdue: Bool {
        guard let end = parseDay(endDate), !(status?.isClosed ?? false) else { return false }
        return end < Calendar.current.startOfDay(for: Date())
    }
    var isDueToday: Bool {
        guard let end = parseDay(endDate), !(status?.isClosed ?? false) else { return false }
        return Calendar.current.isDateInToday(end)
    }
    var overdueDays: Int {
        guard let end = parseDay(endDate) else { return 0 }
        return Calendar.current.dateComponents([.day], from: end, to: Calendar.current.startOfDay(for: Date())).day ?? 0
    }
}

// MARK: Other enums

func moduleStatusLabel(_ s: ModuleStatus?) -> String {
    switch s {
    case .some(.inProgress): return L("module_status_in_progress")
    case .some(.done): return L("module_status_done")
    case .some(.released): return L("module_status_released")
    default: return L("module_status_backlog")
    }
}

func sprintStatusLabel(_ s: SprintStatus?) -> String {
    switch s {
    case .some(.active): return L("sprint_status_active")
    case .some(.completed): return L("sprint_status_completed")
    default: return L("sprint_status_planned")
    }
}

func feedbackStatusLabel(_ s: FeedbackStatus?) -> String { L("feedback_status_\(s?.rawValue ?? "pending")") }
func feedbackTypeLabel(_ t: FeedbackType?) -> String { L("feedback_type_\(t?.rawValue ?? "feature")") }
func initiativeStatusLabel(_ s: InitiativeStatus?) -> String { L("initiative_status_\(s?.rawValue ?? "proposed")") }
func quoteStatusLabel(_ s: String?) -> String { L("quote_status_\(s ?? "draft")") }
func roleLabel(_ role: String?) -> String { L("role_\(role ?? "member")") }
func roleRank(_ role: String?) -> Int { role == "holder" ? 3 : role == "admin" ? 2 : 1 }
func approvalLabel(_ s: String?) -> String { s == "approved" ? L("common_approved") : s == "rejected" ? L("common_rejected") : L("common_pending") }

// MARK: Dates

private let isoFull: ISO8601DateFormatter = {
    let f = ISO8601DateFormatter()
    f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
    return f
}()
private let isoPlain = ISO8601DateFormatter()
private let dayFormatter: DateFormatter = {
    let f = DateFormatter()
    f.calendar = Calendar(identifier: .gregorian)
    f.locale = Locale(identifier: "en_US_POSIX")
    f.dateFormat = "yyyy-MM-dd"
    return f
}()

func parseDate(_ s: String?) -> Date? {
    guard let s, !s.isEmpty, !s.hasPrefix("0001-") else { return nil }
    if s.count == 10 { return dayFormatter.date(from: s) }
    return isoFull.date(from: s) ?? isoPlain.date(from: s)
}

/// Calendar day (local midnight) of a date or date-time string.
func parseDay(_ s: String?) -> Date? { parseDate(s).map { Calendar.current.startOfDay(for: $0) } }

func dayKey(_ d: Date) -> String { dayFormatter.string(from: d) }
func monthKey(_ d: Date) -> String { String(dayKey(d).prefix(7)) }
/// RFC 3339 for a date-time (what the API expects for date fields).
func isoString(_ d: Date) -> String { isoPlain.string(from: d) }
func isoDay(_ d: Date) -> String { isoPlain.string(from: Calendar.current.startOfDay(for: d)) }

func fmtDate(_ s: String?) -> String { parseDate(s).map(fmtDate) ?? "—" }
func fmtDate(_ d: Date) -> String { d.formatted(.dateTime.day(.twoDigits).month(.twoDigits).year()) }
func fmtDayMonth(_ s: String?) -> String { parseDate(s).map(fmtDayMonth) ?? "—" }
func fmtDayMonth(_ d: Date) -> String { d.formatted(.dateTime.day(.twoDigits).month(.twoDigits)) }
func fmtTime(_ s: String?) -> String { parseDate(s).map(fmtTime) ?? "—" }
func fmtTime(_ d: Date) -> String {
    let f = DateFormatter()
    f.dateFormat = "HH:mm"
    return f.string(from: d)
}
func fmtDateTime(_ s: String?) -> String { parseDate(s).map { "\(fmtTime($0)) \(fmtDate($0))" } ?? "—" }

func relativeTime(_ s: String?) -> String {
    guard let d = parseDate(s) else { return "" }
    let diff = Date().timeIntervalSince(d)
    switch diff {
    case ..<45: return L("common_just_now")
    case ..<3600: return L("common_minutes_ago", max(1, Int(diff / 60)))
    case ..<86400: return L("common_hours_ago", Int(diff / 3600))
    case ..<(86400 * 7): return L("common_days_ago", Int(diff / 86400))
    default: return fmtDate(d)
    }
}

func friendlyDate(_ s: String?) -> String {
    guard let d = parseDay(s) else { return "—" }
    let cal = Calendar.current
    if cal.isDateInToday(d) { return L("common_today") }
    if cal.isDateInYesterday(d) { return L("common_yesterday") }
    if cal.isDateInTomorrow(d) { return L("common_tomorrow") }
    return cal.isDate(d, equalTo: Date(), toGranularity: .year) ? fmtDayMonth(d) : fmtDate(d)
}

// MARK: Numbers

func fmtNumber(_ n: Double?, _ maxFraction: Int = 1) -> String {
    (n ?? 0).formatted(.number.precision(.fractionLength(0...maxFraction)))
}
func fmtNumber(_ n: Int?) -> String { (n ?? 0).formatted() }
func fmtHours(_ h: Double?) -> String { fmtNumber(h, 1) }
func fmtHours(_ h: Int?) -> String { fmtNumber(h) }
func hoursShort(_ h: Double?) -> String { L("common_hours_short", fmtHours(h)) }
func hoursShort(_ h: Int?) -> String { L("common_hours_short", fmtHours(h)) }

func formatMoney(_ minor: Int?, currency: String?, minorUnits: Int?) -> String {
    let units = minorUnits ?? 0
    let value = Double(minor ?? 0) / pow(10, Double(units))
    return value.formatted(.currency(code: currency ?? "VND").precision(.fractionLength(units)))
}
func toMinor(_ major: Double, _ minorUnits: Int?) -> Int { Int((major * pow(10, Double(minorUnits ?? 0))).rounded()) }
func fromMinor(_ minor: Int?, _ minorUnits: Int?) -> Double { Double(minor ?? 0) / pow(10, Double(minorUnits ?? 0)) }

/// Parse a number typed with "," or "." as the decimal separator.
func parseDecimal(_ input: String) -> Double? {
    let s = input.replacingOccurrences(of: " ", with: "")
    guard !s.isEmpty else { return nil }
    let comma = s.lastIndex(of: ","), dot = s.lastIndex(of: ".")
    let normalized: String
    if let comma, dot == nil || comma > dot! { normalized = s.replacingOccurrences(of: ".", with: "").replacingOccurrences(of: ",", with: ".") }
    else { normalized = s.replacingOccurrences(of: ",", with: "") }
    return Double(normalized)
}

func formatBytes(_ b: Int?) -> String {
    ByteCountFormatter.string(fromByteCount: Int64(b ?? 0), countStyle: .file)
}

// MARK: People

func initials(_ name: String?) -> String {
    let parts = (name ?? "").split(whereSeparator: \.isWhitespace)
    switch parts.count {
    case 0: return "?"
    case 1: return String(parts[0].prefix(2)).uppercased()
    default: return "\(parts.first!.first!)\(parts.last!.first!)".uppercased()
    }
}

// MARK: Notifications

enum NotificationKind: String {
    case task, comment, approval, attendance, member, feedback, other
    var label: String { L("notif_kind_\(rawValue)") }
}

func notificationKind(_ type: String?) -> NotificationKind {
    guard let type else { return .other }
    if type == "task_comment_added" || type == "task_mentioned" { return .comment }
    if type.hasPrefix("task_") { return .task }
    if type.hasPrefix("attendance") || type.hasPrefix("work_schedule") || type == "late_log_created" || type == "daily_report_reminder" { return .attendance }
    if type.hasPrefix("kpi_sheet") { return .approval }
    if type.contains("member") || type == "workspace_invitation" { return .member }
    if type.contains("feedback") || type == "initiative_created" { return .feedback }
    return .other
}

extension NotificationResponse {
    var dataMap: [String: String] { data ?? [:] }
}

/// Mention tokens `@[Name](userId)` → `@Name` and Markdown stripped, for previews.
func plainText(_ md: String?) -> String {
    var s = md ?? ""
    s = s.replacingOccurrences(of: #"@\[([^\]]+)\]\(([^)]+)\)"#, with: "@$1", options: .regularExpression)
    s = s.replacingOccurrences(of: #"!\[[^\]]*\]\([^)]*\)"#, with: "", options: .regularExpression)
    s = s.replacingOccurrences(of: #"\[([^\]]+)\]\([^)]*\)"#, with: "$1", options: .regularExpression)
    s = s.replacingOccurrences(of: #"[*_`#>]+"#, with: "", options: .regularExpression)
    return s.trimmingCharacters(in: .whitespacesAndNewlines)
}

/// "Preparer · 01/12/2026" for a document signature.
func signatureText(_ s: Signature) -> String {
    let role = L(s.role == "controller" ? "sign_role_controller" : "sign_role_preparer")
    return role + " · " + fmtDate(s.signedAt)
}
