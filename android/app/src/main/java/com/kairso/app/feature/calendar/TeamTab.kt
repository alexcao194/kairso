package com.kairso.app.feature.calendar

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.api.generated.AttendanceStatisticsMemberResponse
import com.kairso.app.data.api.generated.CalendarDayResponse
import com.kairso.app.data.api.generated.MemberCalendarDay
import com.kairso.app.data.api.generated.MemberCalendarResponse
import com.kairso.app.data.api.generated.UpdateWorkScheduleStatusRequest
import com.kairso.app.data.api.generated.WorkScheduleDayResponse
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.dayKey
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.fmtDayMonth
import com.kairso.app.domain.fmtHours
import com.kairso.app.domain.fmtTime
import com.kairso.app.domain.monthKey
import com.kairso.app.domain.parseZoned
import com.kairso.app.feature.analytics.MonthSwitcher
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.DatePickDialog
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.ErrorState
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.LoadingBox
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PillTabs
import com.kairso.app.ui.components.QueryState
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.theme.Hue
import com.kairso.app.ui.theme.K
import com.kairso.app.ui.theme.KColors
import kotlinx.coroutines.delay
import java.time.DayOfWeek
import java.time.Duration
import java.time.LocalDate
import java.time.YearMonth
import java.time.ZonedDateTime
import java.time.format.TextStyle
import java.time.temporal.TemporalAdjusters

// ---- Rules (web/lib/domain/attendance.ts) ----------------------------------------------

/** Where a member stands on a day, in the order the list shows them. */
private enum class LiveState(val today: Int, val other: Int) {
    Working(R.string.team_working, R.string.team_working),
    Absent(R.string.team_absent_today, R.string.team_absent),
    Waiting(R.string.team_waiting_today, R.string.team_waiting),
    Done(R.string.team_done_today, R.string.team_done),
    Off(R.string.team_off, R.string.team_off);

    fun label(isToday: Boolean) = if (isToday) today else other
}

private fun LiveState.hue(k: KColors): Hue = when (this) {
    LiveState.Working -> k.green
    LiveState.Absent -> k.rose
    LiveState.Waiting -> k.amber
    LiveState.Done -> k.blue
    LiveState.Off -> Hue(ink = k.inkMuted, soft = k.border.copy(alpha = 0.5f), line = k.border, vivid = k.inkFaint)
}

/** Minutes from midnight. [open]: a shift that waits for approval, or a check-in with no check-out yet. */
private data class Bar(val start: Int, val end: Int, val label: String, val open: Boolean = false)

private class TeamDay(val state: LiveState, val shifts: List<Bar>, val actual: List<Bar>, val hours: Double, val lateMinutes: Int)

private typealias Span = Pair<ZonedDateTime, ZonedDateTime>

private fun span(a: String?, b: String?): Span? {
    val from = parseZoned(a) ?: return null
    val to = parseZoned(b) ?: return null
    return if (to.isAfter(from)) from to to else null
}

private fun merge(list: List<Span>): List<Span> = list.sortedBy { it.first.toInstant() }.fold(emptyList()) { out, iv ->
    val last = out.lastOrNull()
    if (last != null && !iv.first.isAfter(last.second)) out.dropLast(1) + (last.first to maxOf(last.second, iv.second)) else out + iv
}

private fun hours(list: List<Span>) = list.sumOf { Duration.between(it.first, it.second).seconds } / 3600.0

private fun teamDay(day: MemberCalendarDay?, date: LocalDate, now: ZonedDateTime): TeamDay {
    val midnight = date.atStartOfDay(now.zone)
    val today = now.toLocalDate()
    val isToday = date == today
    fun mins(t: ZonedDateTime) = Duration.between(midnight, t).toMinutes().toInt().coerceIn(0, 1440)

    val sch = day?.schedule
    val pending = sch?.status == "pending"
    val shifts = if (sch?.status == "rejected") emptyList() else sch?.sessions.orEmpty().mapNotNull { s ->
        span(s.startAt, s.endAt)?.let { (a, b) -> Bar(mins(a), mins(b), "${fmtTime(a.toLocalTime())}–${fmtTime(b.toLocalTime())}", pending) }
    }.sortedBy { it.start }

    val present = mutableListOf<Span>()
    var firstIn: Int? = null
    val actual = day?.sessions.orEmpty().mapNotNull { s ->
        val i = parseZoned(s.checkIn?.recordedAt)
        val o = parseZoned(s.checkOut?.recordedAt)
        if (i != null) firstIn = minOf(firstIn ?: mins(i), mins(i))
        when {
            i != null && o != null -> {
                if (o.isAfter(i)) present += i to o
                Bar(mins(i), maxOf(mins(i), mins(o)), "${fmtTime(i.toLocalTime())}–${fmtTime(o.toLocalTime())}")
            }
            i != null -> {
                if (isToday && now.isAfter(i)) present += i to now
                Bar(mins(i), if (isToday) maxOf(mins(now), mins(i)) else mins(i), "${fmtTime(i.toLocalTime())}–…", open = true)
            }
            o != null -> Bar(mins(o), mins(o), "…–${fmtTime(o.toLocalTime())}")
            else -> null
        }
    }.sortedBy { it.start }

    val first = shifts.firstOrNull().takeIf { !pending }
    val state = when {
        isToday && actual.any { it.open } -> LiveState.Working
        actual.isNotEmpty() -> LiveState.Done
        first != null && (date < today || (isToday && mins(now) > first.start)) -> LiveState.Absent
        shifts.isNotEmpty() && date >= today -> LiveState.Waiting
        else -> LiveState.Off
    }
    val late = firstIn?.let { i -> first?.let { maxOf(0, i - it.start) } } ?: 0
    return TeamDay(state, shifts, actual, hours(merge(present)), late)
}

/** Registered hours, and the time present inside them (only finished check-ins count, as on the server). */
private fun plannedHours(day: MemberCalendarDay?): Triple<Double, Double, Double> {
    // As in the monthly statistics, only approved shifts count.
    val shifts = day?.schedule?.takeIf { it.status == "approved" }?.sessions.orEmpty().mapNotNull { span(it.startAt, it.endAt) }
    val present = merge(day?.sessions.orEmpty().mapNotNull { span(it.checkIn?.recordedAt, it.checkOut?.recordedAt) })
    val inside = shifts.flatMap { s -> present.mapNotNull { p -> (maxOf(s.first, p.first) to minOf(s.second, p.second)).takeIf { it.second.isAfter(it.first) } } }
    return Triple(hours(shifts), hours(inside), hours(present))
}

// ---- Screen ----------------------------------------------------------------------------

@Composable
fun TeamTab() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    var mode by rememberSaveable { mutableStateOf("day") }
    var dayText by rememberSaveable { mutableStateOf(LocalDate.now().toString()) }
    var monthText by rememberSaveable { mutableStateOf(YearMonth.now().toString()) }
    val day = LocalDate.parse(dayText)
    val month = YearMonth.parse(monthText)
    val monday = day.with(TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY))
    val from = if (mode == "week") monday else day
    val to = if (mode == "week") monday.plusDays(6) else day
    var filter by rememberSaveable { mutableStateOf<String?>(null) }

    // Closed at first: a long list of requests would push the timeline off the screen.
    var pendingOpen by rememberSaveable { mutableStateOf(false) }

    val pending = rememberQuery(ws.id, topics = setOf(Topic.SCHEDULES)) {
        if (!ws.isAdmin && !ws.can("attendance.manage")) emptyList()
        else app.api.listPendingWorkSchedules(ws.id, status = "pending", limit = 200).items.orEmpty()
    }
    val members = rememberQuery(ws.id, dayKey(from), dayKey(to), topics = setOf(Topic.SCHEDULES, Topic.ATTENDANCE)) {
        app.api.listMembersCalendar(ws.id, dayKey(from), dayKey(to), limit = 200).items.orEmpty()
    }
    val stats = rememberQuery(ws.id, monthText, mode == "month", topics = setOf(Topic.SCHEDULES, Topic.ATTENDANCE)) {
        if (mode == "month") app.api.getAttendanceStatistics(ws.id, month = monthKey(month.atDay(1))).members.orEmpty() else emptyList()
    }
    // Open check-ins and the "now" line move on by themselves.
    val now by produceState(ZonedDateTime.now()) { while (true) { delay(60_000); value = ZonedDateTime.now() } }
    val rows = remember(members.data, day, now) {
        members.data.orEmpty().map { m -> m to teamDay(m.days?.firstOrNull { it.date?.take(10) == dayKey(day) }, day, now) }
            .sortedWith(compareBy<Pair<MemberCalendarResponse, TeamDay>> { it.second.state }.thenBy(String.CASE_INSENSITIVE_ORDER) { it.first.memberName.orEmpty() })
    }
    val shownStats = if (mode == "month") stats else null

    PullToRefreshBox(isRefreshing = false, onRefresh = { pending.refresh(); members.refresh(); stats.refresh() }) {
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
            pendingSchedules(pending.data.orEmpty(), pendingOpen, { pendingOpen = !pendingOpen }) { pending.refresh(); members.refresh() }
            item(key = "mode") {
                PillTabs(
                    listOf("day" to stringResource(R.string.team_day), "week" to stringResource(R.string.common_week), "month" to stringResource(R.string.gantt_month)),
                    mode, { mode = it },
                )
            }
            when (mode) {
                "week" -> {
                    item(key = "week") { WeekSwitcher(monday) { dayText = it.toString() } }
                    if (!stateItem(members, R.string.cal_team_empty)) {
                        items(members.data.orEmpty(), key = { "w" + it.memberId }) { m -> WeekRow(m, monday) { dayText = it.toString(); mode = "day" } }
                        item(key = "wl") { WeekLegend() }
                    }
                }
                "month" -> {
                    item(key = "month") { MonthSwitcher(month) { monthText = it.toString() } }
                    if (!stateItem(shownStats!!, R.string.team_no_data)) items(stats.data.orEmpty(), key = { "s" + it.memberId }) { MonthRow(it) }
                }
                else -> {
                    item(key = "day") { DaySwitcher(day) { dayText = it.toString() } }
                    if (!stateItem(members, R.string.team_no_data)) {
                        val isToday = day == now.toLocalDate()
                        val axis = axisOf(rows.map { it.second }, if (isToday) now.hour * 60 + now.minute else null)
                        val visible = rows.filter { (_, d) -> filter == null || (filter == "late" && d.lateMinutes > 0) || filter == d.state.name }
                        item(key = "chips") { StateChips(rows.map { it.second }, isToday, filter) { filter = it } }
                        item(key = "axis") { AxisRow(axis) }
                        if (visible.isEmpty()) item(key = "none") { EmptyState(stringResource(R.string.team_no_match)) }
                        items(visible, key = { "d" + it.first.memberId }) { (m, d) -> DayRow(m, d, axis, isToday) }
                        item(key = "legend") { DayLegend() }
                    }
                }
            }
        }
    }
}

/** Loading, error or empty in place of the rows; false when there are rows to show. */
private fun LazyListScope.stateItem(q: QueryState<out List<*>>, empty: Int): Boolean {
    val data = q.data
    when {
        data == null && q.error != null -> item(key = "error") { ErrorState(q.error, onRetry = { q.refresh() }) }
        data == null -> item(key = "loading") { LoadingBox() }
        data.isEmpty() -> item(key = "empty") { EmptyState(stringResource(empty)) }
        else -> return false
    }
    return true
}

// ---- Schedules to approve ----------------------------------------------------------------

/** Every day asked for, with its shifts and notes, approved one by one or all together. */
private fun LazyListScope.pendingSchedules(list: List<WorkScheduleDayResponse>, open: Boolean, onToggle: () -> Unit, onChange: () -> Unit) {
    if (list.isEmpty()) return
    val groups = list.groupBy { it.memberId.orEmpty() }.entries.sortedBy { it.value.first().memberName.orEmpty().lowercase() }
    item(key = "ph") {
        KCard(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), onClick = onToggle) {
            Row(Modifier.fillMaxWidth().padding(14.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Icon(Solar.CalendarMark, null, Modifier.size(20.dp), tint = K.colors.violet.ink)
                Text(stringResource(R.string.cal_pending_schedules), style = MaterialTheme.typography.titleSmall)
                Pill(list.size.toString(), K.colors.violet)
                Spacer(Modifier.weight(1f))
                Icon(Solar.AltArrowRight, null, Modifier.size(18.dp).rotate(if (open) -90f else 90f), tint = K.colors.inkFaint)
            }
        }
    }
    if (open) items(groups, key = { "p" + it.key }) { (id, all) -> PendingCard(id, all.sortedBy { it.date }, onChange) }
}

@Composable
private fun PendingCard(memberId: String, days: List<WorkScheduleDayResponse>, onChange: () -> Unit) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    fun approve(ids: List<String>) = actions.run { app.api.approveWorkSchedules(ws.id, memberId, UpdateWorkScheduleStatusRequest(dayIds = ids)); onChange() }
    fun reject(ids: List<String>) = actions.run { app.api.rejectWorkSchedules(ws.id, memberId, UpdateWorkScheduleStatusRequest(dayIds = ids)); onChange() }
    KCard(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Avatar(days.first().memberName, url = days.first().memberAvatar, size = 32.dp, profileId = memberId)
                Text(days.first().memberName.orEmpty(), style = MaterialTheme.typography.titleMedium)
            }
            days.firstNotNullOfOrNull { it.weekNote?.ifBlank { null } }?.let { NoteText(R.string.cal_week_note, it) }
            days.forEach { d ->
                KDivider(start = 0.dp)
                val date = runCatching { LocalDate.parse(d.date.orEmpty().take(10)) }.getOrNull()
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                        if (date != null) Text("${stringResource(weekdayRes(apiDow(date.dayOfWeek)))} · ${fmtDayMonth(date)}", style = MaterialTheme.typography.titleSmall)
                        val shifts = d.sessions.orEmpty().sortedBy { it.startAt }
                        if (shifts.isEmpty()) Text(stringResource(R.string.team_off), style = MaterialTheme.typography.bodyMedium, color = K.colors.inkFaint)
                        shifts.forEach { Mono("${fmtTime(it.startAt)}–${fmtTime(it.endAt)}", color = K.colors.ink, size = 14) }
                        d.note?.ifBlank { null }?.let { NoteText(R.string.common_note, it) }
                    }
                    val ids = listOfNotNull(d.id)
                    IconButton(onClick = { reject(ids) }, colors = IconButtonDefaults.iconButtonColors(K.colors.rose.soft, K.colors.rose.ink)) {
                        Icon(Icons.Filled.Close, stringResource(R.string.common_reject), Modifier.size(20.dp))
                    }
                    IconButton(onClick = { approve(ids) }, colors = IconButtonDefaults.iconButtonColors(K.colors.green.soft, K.colors.green.ink)) {
                        Icon(Icons.Filled.Check, stringResource(R.string.common_approve), Modifier.size(20.dp))
                    }
                }
            }
            KDivider(start = 0.dp)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(onClick = { actions.run { app.api.approveAllWorkSchedules(ws.id, memberId); onChange() } }) { Text(stringResource(R.string.cal_approve_all)) }
                TextButton(onClick = { reject(days.mapNotNull { it.id }) }) { Text(stringResource(R.string.common_reject), color = K.colors.danger) }
            }
        }
    }
}

@Composable
private fun NoteText(label: Int, note: String) =
    Text("${stringResource(label)}: $note", style = MaterialTheme.typography.bodySmall, color = K.colors.inkMuted)

// ---- Day timeline --------------------------------------------------------------------------

@Composable
private fun DaySwitcher(day: LocalDate, onChange: (LocalDate) -> Unit) {
    var picking by remember { mutableStateOf(false) }
    val name = if (day == LocalDate.now()) stringResource(R.string.common_today) else stringResource(weekdayRes(apiDow(day.dayOfWeek)))
    Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        IconButton(onClick = { onChange(day.minusDays(1)) }) { Icon(Solar.AltArrowLeft, null) }
        TextButton(onClick = { picking = true }, modifier = Modifier.weight(1f)) {
            Text("$name · ${fmtDate(day)}", style = MaterialTheme.typography.titleSmall, color = K.colors.ink)
        }
        IconButton(onClick = { onChange(day.plusDays(1)) }) { Icon(Solar.AltArrowRight, null) }
    }
    if (picking) DatePickDialog(day, onDismiss = { picking = false }) { picking = false; onChange(it) }
}

@Composable
private fun StateChips(rows: List<TeamDay>, isToday: Boolean, selected: String?, onSelect: (String?) -> Unit) {
    @Composable
    fun chip(label: String, count: Int, hue: Hue?, key: String?) = FilterChip(
        selected = selected == key,
        onClick = { onSelect(if (selected == key) null else key) },
        label = { Text("$label  $count") },
        leadingIcon = hue?.let { { Box(Modifier.size(8.dp).clip(CircleShape).background(it.vivid)) } },
    )
    Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        chip(stringResource(R.string.common_all), rows.size, null, null)
        LiveState.entries.forEach { s ->
            val n = rows.count { it.state == s }
            if (n > 0 || selected == s.name) chip(stringResource(s.label(isToday)), n, s.hue(K.colors), s.name)
        }
        val late = rows.count { it.lateMinutes > 0 }
        if (late > 0 || selected == "late") chip(stringResource(R.string.cal_tab_late), late, K.colors.amber, "late")
    }
}

/** The hours the day's bars span, on whole hours. */
private class Axis(val from: Int, val to: Int, val now: Int?) {
    fun x(m: Int) = (m.coerceIn(from, to) - from) / (to - from).toFloat()
    /** Few enough for their labels to fit a phone. */
    val ticks get() = (from..to step if (to - from > 12 * 60) 180 else 120).toList()
}

private fun axisOf(rows: List<TeamDay>, now: Int?): Axis {
    val bars = rows.flatMap { it.shifts + it.actual }
    val lo = minOf(8 * 60, bars.minOfOrNull { it.start } ?: 1440, now ?: 1440)
    val hi = maxOf(18 * 60, bars.maxOfOrNull { it.end } ?: 0, now ?: 0)
    return Axis(lo / 60 * 60, minOf(1440, (hi + 59) / 60 * 60), now)
}

@Composable
private fun AxisRow(axis: Axis) {
    BoxWithConstraints(Modifier.fillMaxWidth().background(K.colors.surface).padding(horizontal = 16.dp).height(26.dp).clearAndSetSemantics {}) {
        val w = maxWidth
        // The outer labels would leave the screen if they were centred on their line.
        axis.ticks.forEach { t ->
            Box(Modifier.offset(x = (w * axis.x(t) - 20.dp).coerceIn(0.dp, w - 40.dp)).width(40.dp).padding(top = 6.dp), contentAlignment = Alignment.Center) {
                Mono("%02d:00".format(t / 60), size = 10)
            }
        }
    }
}

@Composable
private fun DayRow(m: MemberCalendarResponse, d: TeamDay, axis: Axis, isToday: Boolean) {
    Column(Modifier.fillMaxWidth().background(K.colors.surface)) {
        KDivider(start = 0.dp)
        Column(Modifier.padding(horizontal = 16.dp, vertical = 10.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Avatar(m.memberName, url = m.memberAvatar, size = 32.dp, profileId = m.memberId)
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                    Text(m.memberName.orEmpty(), style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Pill(stringResource(d.state.label(isToday)), d.state.hue(K.colors))
                        if (d.lateMinutes > 0) Pill(stringResource(R.string.team_late_min, d.lateMinutes), K.colors.amber)
                        if (d.shifts.any { it.open }) Pill(stringResource(R.string.cal_day_pending), K.colors.violet)
                    }
                }
                if (d.hours > 0) Mono(stringResource(R.string.common_hours_short, fmtHours(d.hours)), color = K.colors.ink, size = 14)
            }
            if (d.shifts.isNotEmpty() || d.actual.isNotEmpty()) {
                val text = listOfNotNull(
                    d.shifts.takeIf { it.isNotEmpty() }?.let { l -> stringResource(R.string.cal_tab_schedule) + " " + l.joinToString(", ") { it.label } },
                    d.actual.takeIf { it.isNotEmpty() }?.let { l -> stringResource(R.string.cal_stats_actual) + " " + l.joinToString(", ") { it.label } },
                ).joinToString("\n")
                Track(d, axis, text)
                // Bars too short for their own label: say the times below.
                if ((d.shifts + d.actual).any { it.end - it.start < (axis.to - axis.from) * 0.2 }) {
                    Text(text, style = MaterialTheme.typography.bodySmall, color = K.colors.inkMuted, modifier = Modifier.clearAndSetSemantics {})
                }
            }
        }
    }
}

@Composable
private fun Track(d: TeamDay, axis: Axis, description: String) {
    val k = K.colors
    BoxWithConstraints(Modifier.fillMaxWidth().height(44.dp).clearAndSetSemantics { contentDescription = description }) {
        val w = maxWidth
        Canvas(Modifier.fillMaxSize()) {
            axis.ticks.forEach { t -> val x = axis.x(t) * size.width; drawLine(k.border, Offset(x, 0f), Offset(x, size.height), 0.5.dp.toPx()) }
            fun bar(b: Bar, hue: Hue, top: Float, dashed: Boolean) {
                val x = axis.x(b.start) * size.width
                val box = Size(maxOf(5.dp.toPx(), axis.x(b.end) * size.width - x), 20.dp.toPx())
                val r = CornerRadius(5.dp.toPx())
                drawRoundRect(hue.soft, Offset(x, top), box, r)
                drawRoundRect(hue.vivid.copy(alpha = 0.7f), Offset(x, top), box, r, Stroke(1.dp.toPx(), pathEffect = if (dashed) PathEffect.dashPathEffect(floatArrayOf(8f, 6f)) else null))
            }
            d.shifts.forEach { bar(it, if (it.open) k.violet else k.blue, 1.dp.toPx(), it.open) }
            d.actual.forEach { bar(it, if (it.start == it.end) k.rose else k.green, 23.dp.toPx(), false) }
        }
        @Composable
        fun label(b: Bar, hue: Hue, top: Int) {
            if (w * (axis.x(b.end) - axis.x(b.start)) >= 76.dp) Mono(b.label, Modifier.offset(w * axis.x(b.start) + 5.dp, top.dp), color = hue.ink, size = 10)
        }
        d.shifts.forEach { label(it, if (it.open) k.violet else k.blue, 4) }
        d.actual.forEach { label(it, k.green, 26) }
        axis.now?.let { Box(Modifier.offset(x = w * axis.x(it)).width(1.5.dp).height(44.dp).background(k.danger)) }
    }
}

@Composable
private fun DayLegend() {
    FlowRow(Modifier.padding(16.dp), horizontalArrangement = Arrangement.spacedBy(14.dp)) {
        listOf(R.string.cal_tab_schedule to K.colors.blue, R.string.cal_stats_actual to K.colors.green, R.string.cal_day_pending to K.colors.violet).forEach { (label, hue) ->
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                val shape = RoundedCornerShape(3.dp)
                Box(Modifier.size(14.dp, 10.dp).background(hue.soft, shape).border(1.dp, hue.vivid.copy(alpha = 0.7f), shape))
                Text(stringResource(label), style = MaterialTheme.typography.labelSmall, color = K.colors.inkMuted)
            }
        }
    }
}

// ---- Week ------------------------------------------------------------------------------------

@Composable
private fun WeekRow(m: MemberCalendarResponse, monday: LocalDate, onOpen: (LocalDate) -> Unit) {
    val locale = LocalConfiguration.current.locales[0]
    val days = (0L..6L).map { i -> monday.plusDays(i).let { d -> d to m.days?.firstOrNull { it.date?.take(10) == dayKey(d) } } }
    val hours = days.map { plannedHours(it.second) }
    Column(Modifier.fillMaxWidth().background(K.colors.surface)) {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 10.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Avatar(m.memberName, url = m.memberAvatar, size = 32.dp, profileId = m.memberId)
                Text(m.memberName.orEmpty(), style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                Mono("${fmtHours(hours.sumOf { it.second })} / ${stringResource(R.string.common_hours_short, fmtHours(hours.sumOf { it.first }))}", color = K.colors.ink, size = 13)
            }
            Row {
                days.forEachIndexed { i, (date, day) ->
                    val state = dayState(day?.let { CalendarDayResponse(date = it.date, schedule = it.schedule, sessions = it.sessions) }, date)
                    val (registered, inside, present) = hours[i]
                    val h = if (state == DayState.Extra) present else inside
                    val text = if (h > 0) stringResource(R.string.common_hours_short, fmtHours(h)) else if (registered > 0) "—" else ""
                    val spoken = "${stringResource(weekdayRes(apiDow(date.dayOfWeek)))} ${fmtDayMonth(date)}, ${stringResource(state.label)} $text"
                    Column(
                        Modifier.weight(1f).clip(RoundedCornerShape(8.dp)).clickable { onOpen(date) }.heightIn(min = 52.dp).padding(vertical = 4.dp)
                            .clearAndSetSemantics { contentDescription = spoken },
                        horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        Text("${date.dayOfWeek.getDisplayName(TextStyle.NARROW_STANDALONE, locale)} ${date.dayOfMonth}", style = MaterialTheme.typography.labelSmall, color = K.colors.inkFaint, maxLines = 1, textAlign = TextAlign.Center)
                        Box(Modifier.size(9.dp).clip(CircleShape).background(dayStateHue(K.colors, state)?.vivid ?: K.colors.border))
                        Mono(text, color = K.colors.inkMuted, size = 11)
                    }
                }
            }
        }
        KDivider(start = 0.dp)
    }
}

@Composable
private fun WeekLegend() {
    FlowRow(Modifier.padding(16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        listOf(DayState.Full, DayState.Late, DayState.Missed, DayState.Pending, DayState.Upcoming, DayState.Extra).forEach { s ->
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                Box(Modifier.size(7.dp).clip(CircleShape).background(dayStateHue(K.colors, s)?.vivid ?: K.colors.border))
                Text(stringResource(s.label), style = MaterialTheme.typography.labelSmall, color = K.colors.inkMuted)
            }
        }
    }
}

// ---- Month -----------------------------------------------------------------------------------

@Composable
private fun MonthRow(s: AttendanceStatisticsMemberResponse) {
    val worked = s.attendanceHours ?: 0.0
    val planned = s.registeredHours ?: 0.0
    Column(Modifier.fillMaxWidth().background(K.colors.surface)) {
        Row(Modifier.padding(horizontal = 16.dp, vertical = 10.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Avatar(s.memberName, url = s.memberAvatar, size = 32.dp, profileId = s.memberId)
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(s.memberName.orEmpty(), style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                    Spacer(Modifier.width(8.dp))
                    Mono("${fmtHours(worked)} / ${stringResource(R.string.common_hours_short, fmtHours(planned))}", color = K.colors.ink, size = 13)
                }
                LinearProgressIndicator(progress = { if (planned > 0) (worked / planned).toFloat().coerceIn(0f, 1f) else 0f }, modifier = Modifier.fillMaxWidth(), color = K.colors.green.vivid)
                Text(
                    "${stringResource(R.string.cal_stats_late_days)} ${s.lateDays ?: 0} · ${stringResource(R.string.cal_stats_early_days)} ${s.earlyLeaveDays ?: 0} · " +
                        "${stringResource(R.string.cal_stats_task_hours)} ${stringResource(R.string.common_hours_short, fmtHours(s.estimatedTaskHours))}",
                    style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint,
                )
            }
        }
        KDivider(start = 0.dp)
    }
}
