package com.kairso.app.feature.calendar

import com.kairso.app.ui.icons.Solar
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.InputChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.SheetValue
import androidx.compose.material3.rememberBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.api.generated.CreateLateLogRequest
import com.kairso.app.data.api.generated.SubmitAttendanceCorrectionRequest
import com.kairso.app.data.api.generated.UpdateWorkScheduleStatusRequest
import com.kairso.app.data.api.generated.UpsertDailyReportRequest
import com.kairso.app.data.api.generated.UpsertWorkScheduleRequest
import com.kairso.app.data.api.generated.UpsertWorkSchedulesRequest
import com.kairso.app.data.api.generated.UpsertWorkWeekRequest
import com.kairso.app.data.api.generated.WorkScheduleSessionRequest
import com.kairso.app.data.api.generated.WorkWeekDayRequest
import com.kairso.app.data.api.generated.WorkWeekResponse
import com.kairso.app.data.api.generated.WorkWeekSessionRequest
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.approvalHue
import com.kairso.app.domain.approvalRes
import com.kairso.app.domain.dayKey
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.fmtDateTime
import com.kairso.app.domain.fmtDayMonth
import com.kairso.app.domain.fmtHours
import com.kairso.app.domain.fmtTime
import com.kairso.app.domain.isoDateTime
import com.kairso.app.domain.monthKey
import com.kairso.app.domain.parseDecimal
import com.kairso.app.domain.parseZoned
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.DateField
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.FormDialog
import com.kairso.app.ui.components.FormField
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LoadingBox
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.MemberPickerSheet
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PrimaryButton
import com.kairso.app.ui.components.PropertyRow
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.SecondaryButton
import com.kairso.app.ui.components.TimePickDialog
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.theme.K
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.LocalTime
import java.time.temporal.TemporalAdjusters

private typealias Shift = Pair<LocalTime, LocalTime>

private fun weekdayRes(dow: Int) = when (dow) {
    1 -> R.string.weekday_1; 2 -> R.string.weekday_2; 3 -> R.string.weekday_3; 4 -> R.string.weekday_4
    5 -> R.string.weekday_5; 6 -> R.string.weekday_6; else -> R.string.weekday_0
}

/** java.time Monday=1..Sunday=7 → API 0 (Sunday)..6 (Saturday). */
private fun apiDow(d: DayOfWeek) = d.value % 7

private fun shiftsFromWeek(week: WorkWeekResponse?, dow: Int): List<Shift> =
    week?.days.orEmpty().firstOrNull { it.dayOfWeek == dow }?.sessions.orEmpty().mapNotNull { s ->
        runCatching { LocalTime.parse(s.startTime!!.take(5)) to LocalTime.parse(s.endTime!!.take(5)) }.getOrNull()
    }

@Composable
private fun WeekSwitcher(monday: LocalDate, onChange: (LocalDate) -> Unit) {
    Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        IconButton(onClick = { onChange(monday.minusWeeks(1)) }) { Icon(Solar.AltArrowLeft, null) }
        Text("${fmtDayMonth(monday)} – ${fmtDate(monday.plusDays(6))}", style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f), textAlign = androidx.compose.ui.text.style.TextAlign.Center)
        IconButton(onClick = { onChange(monday.plusWeeks(1)) }) { Icon(Solar.AltArrowRight, null) }
    }
}

// ---- My schedule ---------------------------------------------------------------------

@Composable
fun ScheduleTab() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    var mondayKey by rememberSaveable { mutableStateOf(LocalDate.now().with(TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY)).toString()) }
    val monday = LocalDate.parse(mondayKey)
    val week = (0..6).map { monday.plusDays(it.toLong()) }
    val data = rememberQuery(ws.id, mondayKey, topics = setOf(Topic.SCHEDULES)) {
        coroutineScope {
            val days = async { app.api.listMyWorkSchedules(ws.id, from = dayKey(monday), to = dayKey(monday.plusDays(6)), limit = 50).items.orEmpty() }
            val def = async { runCatching { app.api.getMyWorkWeek(ws.id) }.getOrNull() }
            val company = async { runCatching { app.api.getWorkWeek(ws.id) }.getOrNull() }
            Triple(days.await(), def.await(), company.await())
        }
    }
    val edits = remember(mondayKey) { mutableStateMapOf<LocalDate, List<Shift>>() }
    var weekNote by remember(mondayKey) { mutableStateOf("") }
    var adding by remember { mutableStateOf<LocalDate?>(null) }
    var defaultWeekOpen by remember { mutableStateOf(false) }
    LaunchedEffect(data.data) {
        val (days, _, _) = data.data ?: return@LaunchedEffect
        edits.clear()
        days.forEach { d ->
            val date = LocalDate.parse(d.date.orEmpty().take(10))
            edits[date] = d.sessions.orEmpty().mapNotNull { s ->
                val a = parseZoned(s.startAt)?.toLocalTime(); val b = parseZoned(s.endAt)?.toLocalTime()
                if (a != null && b != null) a to b else null
            }
        }
        weekNote = days.firstNotNullOfOrNull { it.weekNote }.orEmpty()
    }
    val statusByDate = data.data?.first.orEmpty().associate { LocalDate.parse(it.date.orEmpty().take(10)) to it.status?.value }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        item { WeekSwitcher(monday) { mondayKey = it.toString() } }
        item {
            Text(stringResource(R.string.cal_register_hint), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint, modifier = Modifier.padding(horizontal = 16.dp))
            // FlowRow: three chips side by side squeezed "Tuần mặc định của tôi" onto two lines.
            FlowRow(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                AssistChip(onClick = {
                    // Own default week, or the company's when the member hasn't set one.
                    val def = data.data?.second?.takeIf { w -> w.days.orEmpty().any { it.sessions.orEmpty().isNotEmpty() } } ?: data.data?.third
                    week.forEach { d -> edits[d] = shiftsFromWeek(def, apiDow(d.dayOfWeek)) }
                }, label = { Text(stringResource(R.string.cal_use_default_week), maxLines = 1) })
                AssistChip(onClick = {
                    val company = data.data?.third
                    week.forEach { d -> edits[d] = shiftsFromWeek(company, apiDow(d.dayOfWeek)) }
                }, label = { Text(stringResource(R.string.cal_use_company_week), maxLines = 1) }, leadingIcon = { Icon(Solar.Suitcase, null, Modifier.size(16.dp)) })
                AssistChip(onClick = { defaultWeekOpen = true }, label = { Text(stringResource(R.string.cal_default_week), maxLines = 1) }, leadingIcon = { Icon(Solar.CalendarAdd, null, Modifier.size(16.dp)) })
            }
        }
        if (data.data == null) item { LoadingBox() }
        else items(week, key = { it.toString() }) { d ->
            val shifts = edits[d].orEmpty()
            Column(Modifier.fillMaxWidth().background(K.colors.surface).padding(horizontal = 16.dp, vertical = 10.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(stringResource(weekdayRes(apiDow(d.dayOfWeek))), style = MaterialTheme.typography.labelLarge)
                    Spacer(Modifier.width(8.dp))
                    Mono(fmtDayMonth(d))
                    Spacer(Modifier.weight(1f))
                    statusByDate[d]?.let { Pill(stringResource(approvalRes(it)), approvalHue(K.colors, it)) }
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    shifts.forEachIndexed { i, (a, b) ->
                        InputChip(
                            selected = false, onClick = { edits[d] = shifts.filterIndexed { j, _ -> j != i } },
                            label = { Mono("${fmtTime(a)}–${fmtTime(b)}", color = K.colors.ink) },
                            trailingIcon = { Icon(Icons.Default.Close, stringResource(R.string.common_delete), Modifier.size(16.dp)) },
                        )
                    }
                    AssistChip(onClick = { adding = d }, label = { Text(stringResource(R.string.cal_add_session)) }, leadingIcon = { Icon(Solar.Add, null, Modifier.size(16.dp)) })
                }
            }
            KDivider()
        }
        item {
            OutlinedTextField(weekNote, { weekNote = it }, label = { Text(stringResource(R.string.cal_week_note)) }, modifier = Modifier.fillMaxWidth().padding(16.dp))
            PrimaryButton(stringResource(R.string.cal_register_week), loading = actions.busy, modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp), onClick = {
                actions.run(successMessage = null) {
                    app.api.saveMyWorkSchedules(
                        ws.id,
                        UpsertWorkSchedulesRequest(
                            schedules = week.map { d ->
                                UpsertWorkScheduleRequest(
                                    date = dayKey(d),
                                    sessions = edits[d].orEmpty().map { (a, b) -> WorkScheduleSessionRequest(startAt = isoDateTime(d, a), endAt = isoDateTime(d, b)) },
                                )
                            },
                            weekNote = weekNote.ifBlank { null },
                        ),
                    )
                    app.realtime.invalidate(Topic.SCHEDULES)
                    data.refresh()
                }
            })
        }
    }
    adding?.let { d -> ShiftPicker(onDismiss = { adding = null }) { a, b -> edits[d] = edits[d].orEmpty() + (a to b) } }
    if (defaultWeekOpen) WorkWeekEditor(
        title = stringResource(R.string.cal_default_week),
        load = { app.api.getMyWorkWeek(ws.id) },
        save = { app.api.setMyWorkWeek(ws.id, it) },
        onDismiss = { defaultWeekOpen = false; data.refresh() },
    )
}

/** Two time pickers in a row: start, then end. */
@Composable
private fun ShiftPicker(onDismiss: () -> Unit, onPick: (LocalTime, LocalTime) -> Unit) {
    var start by remember { mutableStateOf<LocalTime?>(null) }
    if (start == null) TimePickDialog(LocalTime.of(8, 0), onDismiss = { if (start == null) onDismiss() }) { start = it }
    else TimePickDialog(start!!.plusHours(4), onDismiss = onDismiss) { end -> if (end.isAfter(start)) onPick(start!!, end) }
}

/** Edit a default work week (the user's own or the workspace's). */
@Composable
fun WorkWeekEditor(title: String, load: suspend () -> WorkWeekResponse, save: suspend (UpsertWorkWeekRequest) -> Unit, onDismiss: () -> Unit) {
    val actions = rememberActions()
    val week = rememberQuery(title) { load() }
    val edits = remember { mutableStateMapOf<Int, List<Shift>>() }
    var adding by remember { mutableStateOf<Int?>(null) }
    LaunchedEffect(week.data) { week.data?.let { w -> (0..6).forEach { edits[it] = shiftsFromWeek(w, it) } } }
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = rememberBottomSheetState(SheetValue.Hidden, setOf(SheetValue.Hidden, SheetValue.Expanded))) {
        Column(Modifier.verticalScroll(rememberScrollState()).navigationBarsPadding().padding(bottom = 16.dp)) {
            Text(title, style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
            listOf(1, 2, 3, 4, 5, 6, 0).forEach { dow ->
                Column(Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) {
                    Text(stringResource(weekdayRes(dow)), style = MaterialTheme.typography.labelLarge)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        edits[dow].orEmpty().forEachIndexed { i, (a, b) ->
                            InputChip(
                                selected = false, onClick = { edits[dow] = edits[dow].orEmpty().filterIndexed { j, _ -> j != i } },
                                label = { Mono("${fmtTime(a)}–${fmtTime(b)}", color = K.colors.ink) },
                                trailingIcon = { Icon(Icons.Default.Close, stringResource(R.string.common_delete), Modifier.size(16.dp)) },
                            )
                        }
                        AssistChip(onClick = { adding = dow }, label = { Text(stringResource(R.string.cal_add_session)) })
                    }
                }
            }
            PrimaryButton(stringResource(R.string.common_save), loading = actions.busy, modifier = Modifier.fillMaxWidth().padding(16.dp), onClick = {
                actions.run {
                    save(UpsertWorkWeekRequest(days = (0..6).map { dow ->
                        WorkWeekDayRequest(dayOfWeek = dow, sessions = edits[dow].orEmpty().map { (a, b) -> WorkWeekSessionRequest(startTime = fmtTime(a), endTime = fmtTime(b)) })
                    }))
                    onDismiss()
                }
            })
        }
    }
    adding?.let { dow -> ShiftPicker(onDismiss = { adding = null }) { a, b -> edits[dow] = edits[dow].orEmpty() + (a to b) } }
}

// ---- Correction requests -------------------------------------------------------------

@Composable
fun RequestsTab() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    val canReview = ws.isAdmin || ws.can("attendance.manage")
    val data = rememberQuery(ws.id, topics = setOf(Topic.ATTENDANCE)) {
        coroutineScope {
            val mine = async { app.api.listMyCheckRequests(ws.id, limit = 50).items.orEmpty() }
            val pending = async { if (canReview) runCatching { app.api.listCheckRequests(ws.id, status = "pending", limit = 100).items.orEmpty() }.getOrDefault(emptyList()) else emptyList() }
            mine.await() to pending.await()
        }
    }
    var creating by remember { mutableStateOf(false) }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        item {
            SecondaryButton(stringResource(R.string.cal_correction_new), onClick = { creating = true }, icon = Solar.Add, modifier = Modifier.fillMaxWidth().padding(16.dp))
        }
        val (mine, pending) = data.data ?: (null to null)
        if (mine == null) item { LoadingBox() }
        if (canReview && !pending.isNullOrEmpty()) {
            item { SectionHeader(stringResource(R.string.cal_to_review), count = pending.size) }
            items(pending, key = { "p" + it.id }) { r ->
                KCard(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                    ListRow(
                        r.memberName.orEmpty(),
                        subtitle = "${fmtDateTime(r.checkInAt)} → ${r.checkOutAt?.let { fmtTime(it) } ?: "—"}\n${r.reason.orEmpty()}",
                        leading = { Avatar(r.memberName, url = r.memberAvatar, size = 32.dp, profileId = r.memberId) },
                    )
                    Row(Modifier.padding(start = 12.dp, bottom = 8.dp)) {
                        TextButton(onClick = { actions.run { app.api.approveCheckRequest(ws.id, r.id.orEmpty()); data.refresh() } }) { Text(stringResource(R.string.common_approve)) }
                        TextButton(onClick = { actions.run { app.api.rejectCheckRequest(ws.id, r.id.orEmpty()); data.refresh() } }) { Text(stringResource(R.string.common_reject), color = K.colors.danger) }
                    }
                }
            }
        }
        if (mine != null) {
            item { SectionHeader(stringResource(R.string.cal_my_requests), count = mine.size) }
            if (mine.isEmpty()) item { EmptyState(stringResource(R.string.cal_no_requests)) }
            items(mine, key = { "m" + it.id }) { r ->
                ListRow(
                    "${fmtDateTime(r.checkInAt)} → ${r.checkOutAt?.let { fmtTime(it) } ?: "—"}",
                    subtitle = listOfNotNull(r.reason, r.decidedByName?.let { stringResource(R.string.common_by, it) }).joinToString(" · "),
                    trailing = { Pill(stringResource(approvalRes(r.status?.value)), approvalHue(K.colors, r.status?.value)) },
                )
                KDivider()
            }
        }
    }
    if (creating) {
        var date by remember { mutableStateOf<LocalDate?>(LocalDate.now()) }
        var inTime by remember { mutableStateOf<LocalTime?>(LocalTime.of(8, 0)) }
        var outTime by remember { mutableStateOf<LocalTime?>(LocalTime.of(17, 30)) }
        var pick by remember { mutableStateOf<String?>(null) }
        val now = java.time.LocalDateTime.now()
        val d0 = date ?: LocalDate.now()
        val problem = when {
            inTime == null && outTime == null -> R.string.cal_correction_err_order
            listOfNotNull(inTime, outTime).any { d0.atTime(it).isAfter(now) } -> R.string.cal_correction_err_future
            inTime != null && outTime != null && !outTime!!.isAfter(inTime) -> R.string.cal_correction_err_order
            else -> null
        }
        FormDialog(
            stringResource(R.string.cal_correction_new),
            listOf(FormField("reason", stringResource(R.string.cal_correction_reason), multiline = true, required = true)),
            onDismiss = { creating = false },
            extra = {
                DateField(stringResource(R.string.common_date), date, { date = it }, clearable = false)
                PropertyRow(stringResource(R.string.cal_correction_in), onClick = { pick = "in" }) { Mono(inTime?.let { fmtTime(it) } ?: "—", color = K.colors.ink, size = 14) }
                PropertyRow(stringResource(R.string.cal_correction_out), onClick = { pick = "out" }) { Mono(outTime?.let { fmtTime(it) } ?: "—", color = K.colors.ink, size = 14) }
                problem?.let { Text(stringResource(it), color = K.colors.danger, style = MaterialTheme.typography.bodySmall) }
            },
            canConfirm = problem == null,
        ) { v ->
            val d = date ?: LocalDate.now()
            actions.run {
                app.api.createCheckRequest(
                    ws.id,
                    SubmitAttendanceCorrectionRequest(
                        checkInAt = inTime?.let { isoDateTime(d, it) }, checkOutAt = outTime?.let { isoDateTime(d, it) }, reason = v["reason"],
                    ),
                )
                data.refresh()
            }
        }
        when (pick) {
            "in" -> TimePickDialog(inTime, { pick = null }) { inTime = it }
            "out" -> TimePickDialog(outTime, { pick = null }) { outTime = it }
        }
    }
}

// ---- Daily reports -------------------------------------------------------------------

@Composable
fun ReportsTab() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    val today = LocalDate.now()
    val data = rememberQuery(ws.id, topics = setOf(Topic.ATTENDANCE)) {
        coroutineScope {
            val mine = async { app.api.listMyDailyReports(ws.id, from = dayKey(today.minusDays(30)), to = dayKey(today), limit = 40).items.orEmpty() }
            val team = async {
                if (ws.isAdmin) runCatching { app.api.listDailyReports(ws.id, from = dayKey(today), to = dayKey(today), limit = 100).items.orEmpty() }.getOrDefault(emptyList())
                else emptyList()
            }
            mine.await() to team.await()
        }
    }
    var done by remember { mutableStateOf("") }
    var doing by remember { mutableStateOf("") }
    var issues by remember { mutableStateOf("") }
    LaunchedEffect(data.data) {
        data.data?.first?.firstOrNull { it.date?.take(10) == dayKey(today) }?.let { r ->
            done = r.done.orEmpty(); doing = r.inProgress.orEmpty(); issues = r.issues.orEmpty()
        }
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        item {
            SectionHeader(stringResource(R.string.cal_daily_report) + " · " + fmtDate(today))
            KCard(Modifier.padding(horizontal = 16.dp)) {
                Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(done, { done = it }, label = { Text(stringResource(R.string.cal_report_done)) }, minLines = 3, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(doing, { doing = it }, label = { Text(stringResource(R.string.cal_report_in_progress)) }, minLines = 2, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(issues, { issues = it }, label = { Text(stringResource(R.string.cal_report_issues)) }, minLines = 2, modifier = Modifier.fillMaxWidth())
                    PrimaryButton(stringResource(R.string.common_save), loading = actions.busy, modifier = Modifier.fillMaxWidth(), onClick = {
                        actions.run {
                            app.api.saveMyDailyReport(ws.id, UpsertDailyReportRequest(date = dayKey(today), done = done, inProgress = doing, issues = issues))
                            data.refresh()
                        }
                    })
                }
            }
        }
        val (mine, team) = data.data ?: (emptyList<com.kairso.app.data.api.generated.DailyReportResponse>() to emptyList())
        if (team.isNotEmpty()) {
            item { SectionHeader(stringResource(R.string.cal_tab_team), count = team.size) }
            items(team, key = { "t" + it.id }) { r -> ReportCard(r, showMember = true) }
        }
        item { SectionHeader(stringResource(R.string.cal_tab_reports)) }
        val past = mine.filter { it.date?.take(10) != dayKey(today) }
        if (past.isEmpty()) item { EmptyState(stringResource(R.string.cal_report_empty)) }
        items(past, key = { "m" + it.id }) { r -> ReportCard(r, showMember = false) }
    }
}

@Composable
private fun ReportCard(r: com.kairso.app.data.api.generated.DailyReportResponse, showMember: Boolean) {
    KCard(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (showMember) { Avatar(r.memberName, url = r.memberAvatar, size = 24.dp, profileId = r.memberId); Spacer(Modifier.width(8.dp)); Text(r.memberName.orEmpty(), style = MaterialTheme.typography.labelLarge) }
                Spacer(Modifier.weight(1f))
                Mono(fmtDate(r.date))
            }
            if (!r.done.isNullOrBlank()) { Text(stringResource(R.string.cal_report_done), style = MaterialTheme.typography.labelMedium, color = K.colors.inkFaint); Text(r.done) }
            if (!r.inProgress.isNullOrBlank()) { Text(stringResource(R.string.cal_report_in_progress), style = MaterialTheme.typography.labelMedium, color = K.colors.inkFaint); Text(r.inProgress) }
            if (!r.issues.isNullOrBlank()) { Text(stringResource(R.string.cal_report_issues), style = MaterialTheme.typography.labelMedium, color = K.colors.inkFaint); Text(r.issues) }
        }
    }
}

// ---- Team (admins) -----------------------------------------------------------------

@Composable
fun TeamTab() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    var mondayKey by rememberSaveable { mutableStateOf(LocalDate.now().with(TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY)).toString()) }
    val monday = LocalDate.parse(mondayKey)
    val data = rememberQuery(ws.id, mondayKey, topics = setOf(Topic.SCHEDULES, Topic.ATTENDANCE)) {
        coroutineScope {
            val pending = async { runCatching { app.api.listPendingWorkSchedules(ws.id, status = "pending", limit = 200).items.orEmpty() }.getOrDefault(emptyList()) }
            val cal = async { runCatching { app.api.listMembersCalendar(ws.id, dayKey(monday), dayKey(monday.plusDays(6)), limit = 200).items.orEmpty() }.getOrDefault(emptyList()) }
            val stats = async { runCatching { app.api.getAttendanceStatistics(ws.id, month = monthKey(monday)) }.getOrNull() }
            Triple(pending.await(), cal.await(), stats.await())
        }
    }
    val d = data.data
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        if (d == null) { item { LoadingBox() }; return@LazyColumn }
        val (pending, cal, stats) = d
        val byMember = pending.groupBy { it.memberId.orEmpty() }
        item { SectionHeader(stringResource(R.string.cal_pending_schedules), count = pending.size) }
        if (byMember.isEmpty()) item { EmptyState(stringResource(R.string.cal_no_requests)) }
        items(byMember.entries.toList(), key = { "pm" + it.key }) { (memberId, days) ->
            KCard(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                ListRow(days.first().memberName.orEmpty(), subtitle = days.joinToString(", ") { fmtDayMonth(it.date) }, leading = { Avatar(days.first().memberName, url = days.first().memberAvatar, size = 32.dp, profileId = memberId) })
                Row(Modifier.padding(start = 12.dp, bottom = 8.dp)) {
                    TextButton(onClick = { actions.run { app.api.approveAllWorkSchedules(ws.id, memberId); data.refresh() } }) { Text(stringResource(R.string.cal_approve_all)) }
                    TextButton(onClick = {
                        actions.run { app.api.rejectWorkSchedules(ws.id, memberId, UpdateWorkScheduleStatusRequest(dayIds = days.mapNotNull { it.id })); data.refresh() }
                    }) { Text(stringResource(R.string.common_reject), color = K.colors.danger) }
                }
            }
        }
        item {
            SectionHeader(stringResource(R.string.common_week))
            WeekSwitcher(monday) { mondayKey = it.toString() }
        }
        if (cal.isEmpty()) item { EmptyState(stringResource(R.string.cal_team_empty)) }
        items(cal, key = { "c" + it.memberId }) { m ->
            Row(Modifier.fillMaxWidth().background(K.colors.surface).padding(horizontal = 16.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                Avatar(m.memberName, url = m.memberAvatar, size = 28.dp, profileId = m.memberId)
                Spacer(Modifier.width(8.dp))
                Text(m.memberName.orEmpty(), modifier = Modifier.weight(1f), maxLines = 1)
                (0..6).forEach { i ->
                    val date = monday.plusDays(i.toLong())
                    val day = m.days.orEmpty().firstOrNull { it.date?.take(10) == dayKey(date) }
                    val state = dayState(
                        day?.let { com.kairso.app.data.api.generated.CalendarDayResponse(date = it.date, schedule = it.schedule, sessions = it.sessions) }, date,
                    )
                    Box(Modifier.padding(2.dp).size(14.dp).clip(CircleShape).background(dayStateHue(K.colors, state)?.vivid ?: K.colors.border))
                }
            }
            KDivider()
        }
        stats?.members?.let { members ->
            item { SectionHeader(stringResource(R.string.cal_stats_title)) }
            items(members, key = { "s" + it.memberId }) { s ->
                ListRow(
                    s.memberName.orEmpty(),
                    subtitle = "${stringResource(R.string.cal_stats_hours)} ${fmtHours(s.attendanceHours)}/${fmtHours(s.registeredHours)}h · ${stringResource(R.string.cal_stats_late_days)} ${s.lateDays ?: 0} · ${stringResource(R.string.cal_stats_early_days)} ${s.earlyLeaveDays ?: 0}",
                    leading = { Avatar(s.memberName, url = s.memberAvatar, size = 28.dp, profileId = s.memberId) },
                )
            }
        }
    }
}

// ---- Late arrivals -------------------------------------------------------------------

@Composable
fun LateTab() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    val list = rememberQuery(ws.id, topics = setOf(Topic.PERFORMANCE)) { app.api.listLateLogs(ws.id, limit = 100).items.orEmpty() }
    var creating by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf<String?>(null) }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        if (ws.isAdmin || ws.can("performance.manage")) item {
            SecondaryButton(stringResource(R.string.cal_late_new), onClick = { creating = true }, icon = Solar.Add, modifier = Modifier.fillMaxWidth().padding(16.dp))
        }
        val l = list.data
        if (l == null) item { LoadingBox() }
        else {
            if (l.isEmpty()) item { EmptyState(stringResource(R.string.cal_late_empty)) }
            items(l, key = { it.id.orEmpty() }) { log ->
                ListRow(
                    log.lateUser?.name.orEmpty(),
                    subtitle = listOfNotNull(fmtDateTime(log.lateTime), log.content, log.estimate?.let { stringResource(R.string.common_hours_short, fmtHours(it)) }, log.creator?.name?.let { stringResource(R.string.common_by, it) }).joinToString(" · "),
                    leading = { Avatar(log.lateUser?.name, url = log.lateUser?.avatar, size = 32.dp, profileId = log.lateUser?.id) },
                    trailing = if (ws.isAdmin) ({ IconButton(onClick = { deleting = log.id }) { Icon(Solar.Trash, stringResource(R.string.common_delete), tint = K.colors.inkFaint) } }) else null,
                )
                KDivider()
            }
        }
    }
    if (creating) {
        // Defaults to the caller: a null "who" made Save silently do nothing.
        var who by remember { mutableStateOf(ws.me?.id?.let { it to ws.me?.name.orEmpty() }) }
        var pickWho by remember { mutableStateOf(false) }
        var date by remember { mutableStateOf<LocalDate?>(LocalDate.now()) }
        var time by remember { mutableStateOf<LocalTime?>(LocalTime.of(8, 30)) }
        var pickTime by remember { mutableStateOf(false) }
        FormDialog(
            stringResource(R.string.cal_late_new),
            listOf(
                FormField("content", stringResource(R.string.common_content), multiline = true, required = true),
                FormField("estimate", stringResource(R.string.cal_late_estimate), keyboard = KeyboardType.Decimal),
            ),
            onDismiss = { creating = false },
            extra = {
                PropertyRow(stringResource(R.string.cal_late_who), onClick = { pickWho = true }) { Text(who?.second ?: "—") }
                DateField(stringResource(R.string.common_date), date, { date = it }, clearable = false)
                PropertyRow(stringResource(R.string.cal_late_time), onClick = { pickTime = true }) { Mono(time?.let { fmtTime(it) } ?: "—", color = K.colors.ink, size = 14) }
            },
        ) { v ->
            val target = who ?: return@FormDialog
            actions.run {
                app.api.createLateLog(
                    ws.id,
                    CreateLateLogRequest(
                        content = v["content"].orEmpty().trim(), estimate = parseDecimal(v["estimate"].orEmpty()),
                        lateTime = isoDateTime(date ?: LocalDate.now(), time ?: LocalTime.of(8, 30)), lateUserId = target.first,
                    ),
                )
                list.refresh()
            }
        }
        if (pickWho) MemberPickerSheet(stringResource(R.string.cal_late_who), onDismiss = { pickWho = false }) { id, name -> who = id to name }
        if (pickTime) TimePickDialog(time, { pickTime = false }) { time = it }
    }
    deleting?.let { id ->
        ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { deleting = null }, onConfirm = {
            actions.run { app.api.deleteLateLog(id); list.refresh() }
        })
    }
}

