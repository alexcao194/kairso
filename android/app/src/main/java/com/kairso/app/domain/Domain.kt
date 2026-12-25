package com.kairso.app.domain

import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import com.kairso.app.R
import com.kairso.app.data.api.generated.FeedbackStatus
import com.kairso.app.data.api.generated.FeedbackType
import com.kairso.app.data.api.generated.InitiativeStatus
import com.kairso.app.data.api.generated.ModuleStatus
import com.kairso.app.data.api.generated.SprintStatus
import com.kairso.app.data.api.generated.TaskResponse
import com.kairso.app.data.api.generated.TaskStatus
import com.kairso.app.ui.theme.Hue
import com.kairso.app.ui.theme.KColors
import com.kairso.app.ui.theme.StatusColors
import java.text.NumberFormat
import java.time.Instant
import java.time.LocalDate
import java.time.LocalTime
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.util.Currency
import java.util.Locale
import kotlin.math.abs
import kotlin.math.roundToInt

// ---- Tasks ------------------------------------------------------------------

val TASK_STATUSES = listOf(TaskStatus.Backlog, TaskStatus.Todo, TaskStatus.InProgress, TaskStatus.Review, TaskStatus.Done, TaskStatus.Canceled)

fun TaskStatus?.isClosed() = this == TaskStatus.Done || this == TaskStatus.Canceled

fun statusColors(k: KColors, s: TaskStatus?): StatusColors = when (s) {
    TaskStatus.Todo -> k.stTodo
    TaskStatus.InProgress -> k.stDoing
    TaskStatus.Review -> k.stReview
    TaskStatus.Done -> k.stDone
    TaskStatus.Canceled -> k.stCancel
    else -> k.stBacklog
}

fun statusLabelRes(s: TaskStatus?): Int = when (s) {
    TaskStatus.Todo -> R.string.status_todo
    TaskStatus.InProgress -> R.string.status_in_progress
    TaskStatus.Review -> R.string.status_review
    TaskStatus.Done -> R.string.status_done
    TaskStatus.Canceled -> R.string.status_canceled
    else -> R.string.status_backlog
}

/** API priority (4 = urgent … 1 = low, 0/null = none) → UI level 0..3 (P0..P3). */
fun priorityLevel(api: Int?): Int? = when {
    api == null || api < 1 -> null
    api >= 4 -> 0
    else -> 4 - api
}

fun priorityToApi(level: Int?): Int = if (level == null) 0 else 4 - level

val PRIORITY_LEVELS = listOf(0, 1, 2, 3)

fun priorityLabelRes(level: Int?): Int = when (level) {
    0 -> R.string.priority_0
    1 -> R.string.priority_1
    2 -> R.string.priority_2
    3 -> R.string.priority_3
    else -> R.string.priority_none
}

fun priorityHue(k: KColors, level: Int?): Hue = when (level) {
    0 -> k.rose
    1 -> k.orange
    2 -> k.amber
    else -> k.blue
}

fun TaskResponse.isOverdue(): Boolean {
    val end = parseDate(endDate) ?: return false
    return !status.isClosed() && end.isBefore(LocalDate.now())
}

fun TaskResponse.isDueToday(): Boolean {
    val end = parseDate(endDate) ?: return false
    return !status.isClosed() && end == LocalDate.now()
}

fun TaskResponse.overdueDays(): Int {
    val end = parseDate(endDate) ?: return 0
    return java.time.temporal.ChronoUnit.DAYS.between(end, LocalDate.now()).toInt()
}

// ---- Other enums --------------------------------------------------------------

fun moduleStatusRes(s: ModuleStatus?) = when (s) {
    ModuleStatus.InProgress -> R.string.module_status_in_progress
    ModuleStatus.Done -> R.string.module_status_done
    ModuleStatus.Released -> R.string.module_status_released
    else -> R.string.module_status_backlog
}

fun moduleStatusHue(k: KColors, s: ModuleStatus?) = when (s) {
    ModuleStatus.InProgress -> k.amber
    ModuleStatus.Done -> k.green
    ModuleStatus.Released -> k.violet
    else -> k.blue
}

fun sprintStatusRes(s: SprintStatus?) = when (s) {
    SprintStatus.Active -> R.string.sprint_status_active
    SprintStatus.Completed -> R.string.sprint_status_completed
    else -> R.string.sprint_status_planned
}

fun feedbackStatusRes(s: FeedbackStatus?) = when (s) {
    FeedbackStatus.Discussing -> R.string.feedback_status_discussing
    FeedbackStatus.Acknowledged -> R.string.feedback_status_acknowledged
    FeedbackStatus.InProgress -> R.string.feedback_status_in_progress
    FeedbackStatus.Resolved -> R.string.feedback_status_resolved
    FeedbackStatus.Deployed -> R.string.feedback_status_deployed
    FeedbackStatus.Canceled -> R.string.feedback_status_canceled
    else -> R.string.feedback_status_pending
}

fun feedbackStatusHue(k: KColors, s: FeedbackStatus?) = when (s) {
    FeedbackStatus.Discussing -> k.cyan
    FeedbackStatus.Acknowledged -> k.blue
    FeedbackStatus.InProgress -> k.amber
    FeedbackStatus.Resolved, FeedbackStatus.Deployed -> k.green
    FeedbackStatus.Canceled -> k.rose
    else -> k.violet
}

fun feedbackTypeRes(t: FeedbackType?) = when (t) {
    FeedbackType.Bug -> R.string.feedback_type_bug
    FeedbackType.Improvement -> R.string.feedback_type_improvement
    else -> R.string.feedback_type_feature
}

fun initiativeStatusRes(s: InitiativeStatus?) = when (s) {
    InitiativeStatus.InProgress -> R.string.initiative_status_in_progress
    InitiativeStatus.Accepted -> R.string.initiative_status_accepted
    InitiativeStatus.Rejected -> R.string.initiative_status_rejected
    else -> R.string.initiative_status_proposed
}

fun initiativeStatusHue(k: KColors, s: InitiativeStatus?) = when (s) {
    InitiativeStatus.InProgress -> k.amber
    InitiativeStatus.Accepted -> k.green
    InitiativeStatus.Rejected -> k.rose
    else -> k.blue
}

fun quoteStatusRes(s: String?) = when (s) {
    "sent" -> R.string.quote_status_sent
    "accepted" -> R.string.quote_status_accepted
    "rejected" -> R.string.quote_status_rejected
    "expired" -> R.string.quote_status_expired
    "cancelled" -> R.string.quote_status_cancelled
    else -> R.string.quote_status_draft
}

fun quoteStatusHue(k: KColors, s: String?) = when (s) {
    "sent" -> k.blue
    "accepted" -> k.green
    "rejected" -> k.rose
    "expired", "cancelled" -> k.amber
    else -> k.violet
}

fun roleRes(role: String?) = when (role) {
    "holder" -> R.string.role_holder
    "admin" -> R.string.role_admin
    else -> R.string.role_member
}

fun roleRank(role: String?) = when (role) {
    "holder" -> 3
    "admin" -> 2
    else -> 1
}

fun approvalRes(s: String?) = when (s) {
    "approved" -> R.string.common_approved
    "rejected" -> R.string.common_rejected
    else -> R.string.common_pending
}

fun approvalHue(k: KColors, s: String?) = when (s) {
    "approved" -> k.green
    "rejected" -> k.rose
    else -> k.amber
}

// ---- Dates ----------------------------------------------------------------------

private val zone: ZoneId get() = ZoneId.systemDefault()

fun parseInstant(v: String?): Instant? {
    if (v.isNullOrBlank() || v.startsWith("0001-")) return null
    return runCatching { OffsetDateTime.parse(v).toInstant() }.getOrNull()
        ?: runCatching { Instant.parse(v) }.getOrNull()
        ?: runCatching { LocalDate.parse(v.take(10)).atStartOfDay(zone).toInstant() }.getOrNull()
}

/** Calendar date of a date or date-time string, in the device's zone. */
fun parseDate(v: String?): LocalDate? {
    if (v.isNullOrBlank()) return null
    if (v.length == 10) return runCatching { LocalDate.parse(v) }.getOrNull()
    return parseInstant(v)?.atZone(zone)?.toLocalDate()
}

fun parseZoned(v: String?): ZonedDateTime? = parseInstant(v)?.atZone(zone)

private val dmy = DateTimeFormatter.ofPattern("dd/MM/yyyy")
private val dm = DateTimeFormatter.ofPattern("dd/MM")
private val hm = DateTimeFormatter.ofPattern("HH:mm")

fun fmtDate(v: String?): String = parseDate(v)?.format(dmy) ?: "—"
fun fmtDate(d: LocalDate?): String = d?.format(dmy) ?: "—"
fun fmtDayMonth(v: String?): String = parseDate(v)?.format(dm) ?: "—"
fun fmtDayMonth(d: LocalDate): String = d.format(dm)
fun fmtTime(v: String?): String = parseZoned(v)?.format(hm) ?: "—"
fun fmtTime(t: LocalTime): String = t.format(hm)
fun fmtDateTime(v: String?): String = parseZoned(v)?.let { "${it.format(hm)} ${it.format(dmy)}" } ?: "—"

/** RFC 3339 at local midnight of [d] (what the API expects for date fields). */
fun isoDate(d: LocalDate): String = d.atStartOfDay(zone).format(isoOffset)
/** RFC 3339 with seconds always present: OffsetDateTime.toString() drops ":00" seconds, which Go rejects. */
private val isoOffset = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ssXXX")
fun isoDateTime(d: LocalDate, t: LocalTime): String = d.atTime(t).atZone(zone).format(isoOffset)
fun isoNow(): String = OffsetDateTime.now().format(isoOffset)
fun dayKey(d: LocalDate): String = d.toString()
fun monthKey(d: LocalDate): String = "%04d-%02d".format(d.year, d.monthValue)

@Composable
fun relativeTime(v: String?): String {
    val i = parseInstant(v) ?: return ""
    val diff = (System.currentTimeMillis() - i.toEpochMilli()) / 1000
    return when {
        diff < 45 -> stringResource(R.string.common_just_now)
        diff < 3600 -> stringResource(R.string.common_minutes_ago, (diff / 60).toInt().coerceAtLeast(1))
        diff < 86400 -> stringResource(R.string.common_hours_ago, (diff / 3600).toInt())
        diff < 86400 * 7 -> stringResource(R.string.common_days_ago, (diff / 86400).toInt())
        else -> fmtDate(v)
    }
}

@Composable
fun friendlyDate(v: String?): String {
    val d = parseDate(v) ?: return "—"
    val today = LocalDate.now()
    return when (d) {
        today -> stringResource(R.string.common_today)
        today.minusDays(1) -> stringResource(R.string.common_yesterday)
        today.plusDays(1) -> stringResource(R.string.common_tomorrow)
        else -> if (d.year == today.year) fmtDayMonth(d) else fmtDate(d)
    }
}

// ---- Numbers ---------------------------------------------------------------------

fun fmtNumber(n: Number?, maxFraction: Int = 1): String {
    if (n == null) return "0"
    val f = NumberFormat.getNumberInstance(Locale.getDefault())
    f.maximumFractionDigits = maxFraction
    return f.format(n)
}

fun fmtHours(h: Number?): String = fmtNumber(h ?: 0, 1)

fun formatMoney(minor: Long?, currency: String?, minorUnits: Int?): String {
    val units = minorUnits ?: 0
    var value = (minor ?: 0).toDouble()
    repeat(units) { value /= 10 }
    return runCatching {
        val f = NumberFormat.getCurrencyInstance(Locale.getDefault())
        f.currency = Currency.getInstance(currency ?: "VND")
        f.minimumFractionDigits = units
        f.maximumFractionDigits = units
        f.format(value)
    }.getOrElse { "${fmtNumber(value, units)} ${currency.orEmpty()}" }
}

fun toMinor(major: Double, minorUnits: Int?): Long {
    var v = major
    repeat(minorUnits ?: 0) { v *= 10 }
    return v.roundToInt().toLong()
}

fun fromMinor(minor: Long?, minorUnits: Int?): Double {
    var v = (minor ?: 0).toDouble()
    repeat(minorUnits ?: 0) { v /= 10 }
    return v
}

/** Parse a number typed with either "," or "." as the decimal separator. */
fun parseDecimal(input: String): Double? {
    val s = input.trim().replace(" ", "")
    if (s.isEmpty()) return null
    val lastComma = s.lastIndexOf(',')
    val lastDot = s.lastIndexOf('.')
    val normalized = when {
        lastComma > lastDot -> s.replace(".", "").replace(',', '.')
        else -> s.replace(",", "")
    }
    return normalized.toDoubleOrNull()
}

fun formatBytes(bytes: Long?): String {
    val b = bytes ?: 0
    if (b < 1024) return "$b B"
    val kb = b / 1024.0
    if (kb < 1024) return "${fmtNumber(kb)} KB"
    val mb = kb / 1024
    if (mb < 1024) return "${fmtNumber(mb)} MB"
    return "${fmtNumber(mb / 1024)} GB"
}

// ---- People -----------------------------------------------------------------------

fun initials(name: String?): String {
    val parts = name.orEmpty().trim().split(Regex("\\s+")).filter { it.isNotEmpty() }
    return when (parts.size) {
        0 -> "?"
        1 -> parts[0].take(2).uppercase()
        else -> "${parts.first().first()}${parts.last().first()}".uppercase()
    }
}

fun hueFor(k: KColors, seed: String?): Hue {
    var h = 0
    for (ch in seed.orEmpty()) h = h * 31 + ch.code
    return k.hues[abs(h) % k.hues.size]
}

// ---- Notifications ------------------------------------------------------------------

enum class NotificationKind(val labelRes: Int) {
    Task(R.string.notif_kind_task), Comment(R.string.notif_kind_comment), Approval(R.string.notif_kind_approval),
    Attendance(R.string.notif_kind_attendance), Member(R.string.notif_kind_member), Feedback(R.string.notif_kind_feedback),
    Other(R.string.notif_kind_other),
}

fun notificationKind(type: String?): NotificationKind = when {
    type == null -> NotificationKind.Other
    type == "task_comment_added" || type == "task_mentioned" -> NotificationKind.Comment
    type.startsWith("task_") -> NotificationKind.Task
    type.startsWith("attendance") || type.startsWith("work_schedule") || type == "late_log_created" || type == "daily_report_reminder" -> NotificationKind.Attendance
    type.startsWith("kpi_sheet") -> NotificationKind.Approval
    type.contains("member") || type == "workspace_invitation" -> NotificationKind.Member
    type.contains("feedback") || type == "initiative_created" -> NotificationKind.Feedback
    else -> NotificationKind.Other
}

fun notificationHue(k: KColors, kind: NotificationKind) = when (kind) {
    NotificationKind.Task -> k.blue
    NotificationKind.Comment -> k.cyan
    NotificationKind.Approval -> k.violet
    NotificationKind.Attendance -> k.teal
    NotificationKind.Member -> k.green
    NotificationKind.Feedback -> k.pink
    NotificationKind.Other -> k.blue
}
