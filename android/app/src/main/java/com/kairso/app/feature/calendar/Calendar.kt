package com.kairso.app.feature.calendar

import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.components.KTab
import android.Manifest
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.automirrored.filled.Login
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.PrimaryScrollableTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.api.generated.AttendanceStatusResponse
import com.kairso.app.data.api.generated.AttendanceType
import com.kairso.app.data.api.generated.CalendarDayResponse
import com.kairso.app.data.attendanceCheckBody
import com.kairso.app.data.hasLocationPermission
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.dayKey
import com.kairso.app.domain.fmtHours
import com.kairso.app.domain.fmtNumber
import com.kairso.app.domain.fmtTime
import com.kairso.app.domain.monthKey
import com.kairso.app.domain.parseZoned
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Metric
import com.kairso.app.ui.components.MetricStrip
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PrimaryButton
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.IconTile
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.theme.Hue
import com.kairso.app.ui.theme.K
import com.kairso.app.ui.theme.KColors
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.YearMonth
import java.time.format.TextStyle

enum class DayState(val label: Int) {
    Full(R.string.cal_day_full), Late(R.string.cal_day_late), Missed(R.string.cal_day_missed), Off(R.string.cal_day_off),
    Pending(R.string.cal_day_pending), Upcoming(R.string.cal_day_upcoming), Extra(R.string.cal_day_extra),
}

fun dayStateHue(k: KColors, s: DayState): Hue? = when (s) {
    DayState.Full -> k.green
    DayState.Late -> k.amber
    DayState.Missed -> k.rose
    DayState.Pending -> k.violet
    DayState.Upcoming -> k.blue
    DayState.Extra -> k.teal
    DayState.Off -> null
}

/** Attendance outcome of one day, from the registered schedule and the check-ins. */
fun dayState(d: CalendarDayResponse?, date: LocalDate): DayState {
    val planned = d?.schedule?.sessions.orEmpty()
    val attended = d?.sessions.orEmpty().filter { it.checkIn != null }
    val today = LocalDate.now()
    if (d?.schedule?.status == "pending") return DayState.Pending
    if (planned.isEmpty()) return if (attended.isNotEmpty()) DayState.Extra else DayState.Off
    if (date.isAfter(today)) return DayState.Upcoming
    if (attended.isEmpty()) return if (date == today) DayState.Upcoming else DayState.Missed
    val firstIn = attended.mapNotNull { parseZoned(it.checkIn?.recordedAt) }.minOrNull()
    val lastOut = attended.mapNotNull { parseZoned(it.checkOut?.recordedAt) }.maxOrNull()
    val start = planned.mapNotNull { parseZoned(it.startAt) }.minOrNull()
    val end = planned.mapNotNull { parseZoned(it.endAt) }.maxOrNull()
    val late = firstIn != null && start != null && firstIn.isAfter(start.plusMinutes(5))
    val early = date != today && (lastOut == null || (end != null && lastOut.isBefore(end.minusMinutes(5))))
    return if (late || early) DayState.Late else DayState.Full
}

private val CAL_TABS = listOf(
    "month" to R.string.cal_tab_month,
    "schedule" to R.string.cal_tab_schedule,
    "requests" to R.string.cal_tab_requests,
    "reports" to R.string.cal_tab_reports,
    "team" to R.string.cal_tab_team,
    "late" to R.string.cal_tab_late,
)

@Composable
fun CalendarScreen(initialTab: String) {
    val ws = LocalWorkspace.current
    var tab by rememberSaveable { mutableStateOf(initialTab) }
    val tabs = CAL_TABS.filter { it.first != "team" || ws.isAdmin || ws.can("attendance.view_all") }
    Scaffold(
        topBar = {
            Column {
                KTopBar(stringResource(R.string.cal_title), showMenu = true)
                PrimaryScrollableTabRow(selectedTabIndex = tabs.indexOfFirst { it.first == tab }.coerceAtLeast(0), containerColor = MaterialTheme.colorScheme.background, contentColor = MaterialTheme.colorScheme.onSurface, edgePadding = 8.dp) {
                    tabs.forEach { (k, l) -> KTab(tab == k, onClick = { tab = k }, text = { Text(stringResource(l)) }) }
                }
            }
        },
        containerColor = K.colors.bg,
    ) { pad ->
        Box(Modifier.padding(pad).fillMaxSize()) {
            when (tab) {
                "schedule" -> ScheduleTab()
                "requests" -> RequestsTab()
                "reports" -> ReportsTab()
                "team" -> TeamTab()
                "late" -> LateTab()
                else -> MonthTab()
            }
        }
    }
}

@Composable
private fun MonthTab() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    var month by rememberSaveable { mutableStateOf(YearMonth.now().toString()) }
    val ym = YearMonth.parse(month)
    var selected by rememberSaveable { mutableStateOf(LocalDate.now().toString()) }
    val days = rememberQuery(ws.id, month, topics = setOf(Topic.ATTENDANCE, Topic.SCHEDULES)) {
        app.api.listMyCalendarEvents(ws.id, dayKey(ym.atDay(1)), dayKey(ym.atEndOfMonth())).associateBy { it.date.orEmpty().take(10) }
    }
    val stats = rememberQuery(ws.id, month, topics = setOf(Topic.ATTENDANCE)) {
        runCatching { app.api.getMyAttendanceStatistics(ws.id, month = monthKey(ym.atDay(1))) }.getOrNull()
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 32.dp)) {
        item { CheckInCard { days.refresh(); stats.refresh() } }
        item {
            stats.data?.let { s ->
                SectionHeader(stringResource(R.string.cal_stats_title))
                MetricStrip(
                    listOf(
                        Metric(stringResource(R.string.cal_stats_hours), stringResource(R.string.common_hours_short, fmtHours(s.attendanceHours)), K.colors.green, Solar.Suitcase),
                        Metric(stringResource(R.string.cal_stats_registered), stringResource(R.string.common_hours_short, fmtHours(s.registeredHours)), K.colors.blue, Solar.Clock),
                        Metric(stringResource(R.string.cal_stats_late_days), fmtNumber(s.lateDays), K.colors.amber, Solar.Stopwatch),
                        Metric(stringResource(R.string.cal_stats_early_days), fmtNumber(s.earlyLeaveDays), K.colors.orange, Solar.CalendarMark),
                        Metric(stringResource(R.string.cal_stats_task_hours), stringResource(R.string.common_hours_short, fmtHours(s.estimatedTaskHours)), K.colors.violet, Solar.Clock),
                    ),
                )
            }
        }
        item {
            KCard(Modifier.padding(16.dp)) {
                Row(Modifier.fillMaxWidth().padding(horizontal = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    IconButton(onClick = { month = ym.minusMonths(1).toString() }) { Icon(Solar.AltArrowLeft, null) }
                    Text(
                        "${ym.month.getDisplayName(TextStyle.FULL_STANDALONE, LocalConfiguration.current.locales[0]).replaceFirstChar { it.uppercase() }} ${ym.year}",
                        style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f),
                        textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                    )
                    IconButton(onClick = { month = ym.plusMonths(1).toString() }) { Icon(Solar.AltArrowRight, null) }
                }
                MonthGrid(ym, days.data.orEmpty(), LocalDate.parse(selected)) { selected = it.toString() }
                Legend()
            }
        }
        item { DayDetails(LocalDate.parse(selected), days.data?.get(selected)) }
    }
}

@Composable
private fun MonthGrid(ym: YearMonth, days: Map<String, CalendarDayResponse>, selected: LocalDate, onSelect: (LocalDate) -> Unit) {
    val first = ym.atDay(1)
    val lead = (first.dayOfWeek.value + 6) % 7
    val cells = lead + ym.lengthOfMonth()
    val rows = (cells + 6) / 7
    val today = LocalDate.now()
    Column(Modifier.padding(horizontal = 8.dp)) {
        Row {
            (1..7).forEach { dow ->
                Text(
                    DayOfWeek.of(dow).getDisplayName(TextStyle.NARROW, LocalConfiguration.current.locales[0]),
                    modifier = Modifier.weight(1f), textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                    style = MaterialTheme.typography.labelSmall, color = K.colors.inkFaint,
                )
            }
        }
        repeat(rows) { r ->
            Row {
                repeat(7) { c ->
                    val idx = r * 7 + c - lead
                    if (idx < 0 || idx >= ym.lengthOfMonth()) Spacer(Modifier.weight(1f).aspectRatio(1f))
                    else {
                        val date = ym.atDay(idx + 1)
                        val d = days[date.toString()]
                        val state = dayState(d, date)
                        val hue = dayStateHue(K.colors, state)
                        val weekend = date.dayOfWeek == DayOfWeek.SATURDAY || date.dayOfWeek == DayOfWeek.SUNDAY
                        Box(
                            Modifier.weight(1f).aspectRatio(1f).padding(2.dp)
                                .clip(CircleShape)
                                .background(if (date == selected) K.colors.accentSoft else Color.Transparent)
                                .then(if (date == today) Modifier.border(1.5.dp, K.colors.accent, CircleShape) else Modifier)
                                .clickable { onSelect(date) },
                            contentAlignment = Alignment.Center,
                        ) {
                            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                Text(
                                    "${date.dayOfMonth}", style = MaterialTheme.typography.bodyMedium,
                                    fontWeight = if (date == today || date == selected) FontWeight.SemiBold else FontWeight.Normal,
                                    color = if (date == today) K.colors.accent else if (weekend) K.colors.inkFaint else MaterialTheme.colorScheme.onSurface,
                                )
                                Row(horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                                    if (hue != null) Box(Modifier.size(6.dp).clip(CircleShape).background(hue.vivid))
                                    if (d?.events.orEmpty().isNotEmpty()) Box(Modifier.size(6.dp).clip(CircleShape).background(K.colors.pink.vivid))
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

/** Every dot the month grid can show, events included (their pink dot was missing and read as "missed"). */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun Legend() {
    androidx.compose.foundation.layout.FlowRow(
        Modifier.fillMaxWidth().padding(12.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        val items = listOf(DayState.Full, DayState.Late, DayState.Missed, DayState.Pending, DayState.Upcoming, DayState.Extra)
            .map { stringResource(it.label) to dayStateHue(K.colors, it)!!.vivid } +
            (stringResource(R.string.cal_legend_event) to K.colors.pink.vivid)
        items.forEach { (label, color) ->
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.size(7.dp).clip(CircleShape).background(color))
                Spacer(Modifier.width(4.dp))
                Text(label, style = MaterialTheme.typography.labelSmall, color = K.colors.inkMuted)
            }
        }
    }
}

@Composable
private fun DayDetails(date: LocalDate, d: CalendarDayResponse?) {
    val state = dayState(d, date)
    Column {
        SectionHeader(com.kairso.app.domain.fmtDate(date), action = {
            dayStateHue(K.colors, state)?.let { Pill(stringResource(state.label), it, dot = true, modifier = Modifier.padding(end = 8.dp)) }
        })
        KCard(Modifier.padding(horizontal = 16.dp)) {
            val planned = d?.schedule?.sessions.orEmpty()
            val attended = d?.sessions.orEmpty()
            val events = d?.events.orEmpty()
            if (planned.isEmpty() && attended.isEmpty() && events.isEmpty()) EmptyState(stringResource(R.string.cal_no_events))
            planned.forEach { s ->
                ListRow(stringResource(R.string.cal_session, fmtTime(s.startAt), fmtTime(s.endAt)), leading = { IconTile(Solar.Clock, K.colors.blue, 30.dp) })
            }
            attended.forEach { s ->
                ListRow(
                    stringResource(R.string.cal_in_out, fmtTime(s.checkIn?.recordedAt), s.checkOut?.recordedAt?.let { fmtTime(it) } ?: "—"),
                    subtitle = s.checkIn?.distanceMeters?.let { stringResource(R.string.cal_distance, fmtNumber(it, 0)) },
                    leading = { IconTile(Solar.Login, K.colors.green, 30.dp) },
                )
            }
            events.forEach { e ->
                val birthday = e.type == "birthday"
                ListRow(
                    e.title.orEmpty(),
                    subtitle = stringResource(if (birthday) R.string.cal_event_birthday else R.string.cal_event_holiday),
                    leading = { IconTile(if (birthday) Solar.Gift else Solar.Confetti, if (birthday) K.colors.pink else K.colors.orange, 30.dp) },
                )
            }
        }
    }
}

/** Today's attendance: where you are relative to the office and the next action. */
@Composable
private fun CheckInCard(onChanged: () -> Unit) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    var status by remember { mutableStateOf<AttendanceStatusResponse?>(null) }
    var permissionAsked by remember { mutableStateOf(false) }
    var version by remember { mutableIntStateOf(0) }
    val permission = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { version++ }
    LaunchedEffect(version) {
        if (!hasLocationPermission(ctx) && !permissionAsked) {
            permissionAsked = true
            permission.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION))
            return@LaunchedEffect
        }
        status = runCatching { app.api.checkAttendanceStatus(ws.id, attendanceCheckBody(ctx)) }.getOrNull()
    }
    val today = rememberQuery(ws.id, version, topics = setOf(Topic.ATTENDANCE)) {
        app.api.listMyCalendarEvents(ws.id, dayKey(LocalDate.now()), dayKey(LocalDate.now())).firstOrNull()
    }
    val s = status
    KCard(Modifier.padding(16.dp)) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            val sessions = today.data?.sessions.orEmpty()
            val lastIn = sessions.lastOrNull { it.checkIn != null }
            Text(com.kairso.app.domain.fmtDate(LocalDate.now()), style = MaterialTheme.typography.labelMedium, color = K.colors.inkFaint)
            if (lastIn != null) {
                Text(stringResource(R.string.cal_checked_in, fmtTime(lastIn.checkIn?.recordedAt)), style = MaterialTheme.typography.titleSmall)
                lastIn.checkOut?.let { Text(stringResource(R.string.cal_checked_out, fmtTime(it.recordedAt)), color = K.colors.inkMuted) }
            } else Text(stringResource(R.string.home_not_checked_in), style = MaterialTheme.typography.titleSmall)
            when {
                !hasLocationPermission(ctx) -> Text(stringResource(R.string.cal_location_needed), color = K.colors.amber.ink, style = MaterialTheme.typography.bodySmall)
                s?.isConfigured == false -> Text(stringResource(R.string.cal_not_configured), color = K.colors.inkFaint, style = MaterialTheme.typography.bodySmall)
                s != null -> Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    s.distanceMeters?.let { Mono(stringResource(R.string.cal_distance, fmtNumber(it, 0))) }
                    if (s.valid == false) Pill(s.validationMsg.orEmpty(), K.colors.rose)
                }
            }
            // Today's sessions decide (an open one means check-out): the status call waits for a location
            // fix, so the button lagged behind the "checked in" line.
            val isOut = if (today.data != null || !today.loading) lastIn != null && lastIn.checkOut == null else s?.nextAction == AttendanceType.CheckOut
            PrimaryButton(
                stringResource(if (isOut) R.string.cal_check_out else R.string.cal_check_in),
                icon = if (isOut) Solar.Logout else Solar.Login,
                loading = actions.busy,
                modifier = Modifier.fillMaxWidth(),
                onClick = {
                    actions.run {
                        val body = attendanceCheckBody(ctx)
                        if (isOut) app.api.checkOut(ws.id, body) else app.api.checkIn(ws.id, body)
                        app.realtime.invalidate(Topic.ATTENDANCE)
                        version++
                        onChanged()
                    }
                },
            )
        }
    }
}
