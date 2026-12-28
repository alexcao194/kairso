package com.kairso.app.feature.analytics

import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.components.KTab
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.api.generated.KPIMemberResponse
import com.kairso.app.data.api.generated.MemberTaskBrief
import com.kairso.app.data.api.generated.SetAttitudeRequest
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.fmtHours
import com.kairso.app.domain.fmtNumber
import com.kairso.app.domain.parseDecimal
import com.kairso.app.domain.priorityLevel
import com.kairso.app.domain.statusLabelRes
import com.kairso.app.feature.projects.StatusBar
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.FormDialog
import com.kairso.app.ui.components.FormField
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LoadingBox
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Metric
import com.kairso.app.ui.components.MetricStrip
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.PriorityTag
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.components.shareBytes
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.K
import java.time.YearMonth

@Composable
internal fun MonthSwitcher(month: YearMonth, onChange: (YearMonth) -> Unit) {
    Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        IconButton(onClick = { onChange(month.minusMonths(1)) }) { Icon(Solar.AltArrowLeft, null) }
        Text("%02d/%d".format(month.monthValue, month.year), style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f), textAlign = androidx.compose.ui.text.style.TextAlign.Center)
        IconButton(onClick = { onChange(month.plusMonths(1)) }, enabled = month < YearMonth.now()) { Icon(Solar.AltArrowRight, null) }
    }
}

@Composable
fun AnalyticsScreen(initialTab: String = "kpi") {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val ctx = LocalContext.current
    val kpiFile = stringResource(R.string.file_kpi)
    val actions = rememberActions()
    var picked by rememberSaveable { mutableStateOf(initialTab) }
    var monthKey by rememberSaveable { mutableStateOf(YearMonth.now().toString()) }
    val month = YearMonth.parse(monthKey)
    val tabs = (if (ws.kpiOn) listOf("kpi" to R.string.analytics_tab_kpi, "sheets" to R.string.analytics_tab_sheets) else emptyList()) +
        listOf("tasks" to R.string.analytics_tab_tasks, "attendance" to R.string.analytics_tab_attendance)
    val tab = tabs.firstOrNull { it.first == picked }?.first ?: tabs.first().first
    Scaffold(
        topBar = {
            Column {
                KTopBar(stringResource(R.string.analytics_title), onBack = { nav.back() }, actions = {
                    if (tab == "sheets") IconButton(onClick = {
                        actions.run { shareBytes(ctx, app.api.exportKpiPdf(ws.id, monthKey), "$kpiFile-$monthKey.pdf", "application/pdf") }
                    }) { Icon(Solar.Download, stringResource(R.string.common_export_pdf)) }
                    else if (ws.isAdmin && ws.kpiOn) IconButton(onClick = {
                        actions.run { shareBytes(ctx, app.api.exportKpi(ws.id, monthKey), "$kpiFile-$monthKey.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet") }
                    }) { Icon(Solar.Download, stringResource(R.string.common_export_excel)) }
                })
                PrimaryTabRow(selectedTabIndex = tabs.indexOfFirst { it.first == tab }, containerColor = MaterialTheme.colorScheme.background, contentColor = MaterialTheme.colorScheme.onSurface) {
                    tabs.forEach { (k, l) -> KTab(tab == k, onClick = { picked = k }, text = { Text(stringResource(l)) }) }
                }
            }
        },
        containerColor = K.colors.bg,
    ) { pad ->
        Box(Modifier.padding(pad).fillMaxSize()) {
            when (tab) {
                "sheets" -> KpiSheetsTab(month) { monthKey = it.toString() }
                "tasks" -> TaskStatsTab(month) { monthKey = it.toString() }
                "attendance" -> AttendanceStatsTab(month) { monthKey = it.toString() }
                else -> KpiTab(month) { monthKey = it.toString() }
            }
        }
    }
}

@Composable
private fun KpiTab(month: YearMonth, onMonth: (YearMonth) -> Unit) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val actions = rememberActions()
    val mine = rememberQuery(ws.id, month, topics = setOf(Topic.PERFORMANCE)) { runCatching { app.api.getMyKpi(ws.id, month.toString()) }.getOrNull() }
    val team = rememberQuery(ws.id, month, topics = setOf(Topic.PERFORMANCE)) {
        if (ws.isAdmin) runCatching { app.api.getKpi(ws.id, month.toString()) }.getOrDefault(emptyList()) else emptyList()
    }
    var scoring by remember { mutableStateOf<KPIMemberResponse?>(null) }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        item { MonthSwitcher(month, onMonth) }
        item {
            SectionHeader(stringResource(R.string.analytics_my_kpi))
            val k = mine.data
            if (k == null && mine.loading) LoadingBox()
            else if (k == null) EmptyState(stringResource(R.string.analytics_no_data))
            else KpiCard(k)
        }
        val members = team.data.orEmpty()
        if (members.isNotEmpty()) {
            item { SectionHeader(stringResource(R.string.analytics_team_kpi), count = members.size) }
            items(members.sortedByDescending { it.totalKpi ?: 0.0 }, key = { it.memberId.orEmpty() }) { m ->
                KCard(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                    ListRow(
                        m.memberName.orEmpty(),
                        subtitle = "${stringResource(R.string.kpi_progress)} ${fmtNumber(m.progress?.kpi)} · ${stringResource(R.string.kpi_quality)} ${fmtNumber(m.quality?.kpi)} · ${stringResource(R.string.kpi_attitude)} ${fmtNumber(m.attitude?.kpi)}",
                        leading = { Avatar(m.memberName, url = m.memberAvatar, size = 32.dp, profileId = m.memberId) },
                        trailing = { Text(fmtNumber(m.totalKpi), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold, color = K.colors.accentInk) },
                        onClick = { nav.member(m.memberId.orEmpty()) },
                    )
                    TextButton(onClick = { scoring = m }, modifier = Modifier.padding(start = 8.dp)) { Text(stringResource(R.string.kpi_set_attitude)) }
                }
            }
        }
    }
    scoring?.let { m ->
        FormDialog(
            stringResource(R.string.kpi_set_attitude) + " · " + m.memberName.orEmpty(),
            listOf(
                FormField("score", stringResource(R.string.kpi_score), m.attitude?.score?.let { fmtNumber(it) }.orEmpty(), keyboard = KeyboardType.Decimal, required = true),
                FormField("comment", stringResource(R.string.kpi_comment), m.attitude?.comment.orEmpty(), multiline = true),
            ),
            onDismiss = { scoring = null },
        ) { v ->
            actions.run {
                app.api.setAttitude(ws.id, SetAttitudeRequest(comment = v["comment"], memberId = m.memberId, month = month.toString(), score = parseDecimal(v["score"].orEmpty())))
                team.refresh()
            }
        }
    }
}

@Composable
private fun KpiCard(k: KPIMemberResponse) {
    KCard(Modifier.padding(horizontal = 16.dp)) {
        Column(Modifier.padding(16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(stringResource(R.string.kpi_total), style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
                Text(fmtNumber(k.totalKpi), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold, color = K.colors.accentInk)
            }
            listOf(
                R.string.kpi_progress to k.progress?.kpi,
                R.string.kpi_quality to k.quality?.kpi,
                R.string.kpi_punctuality to k.punctuality?.kpi,
                R.string.kpi_initiative to k.initiative?.kpi,
                R.string.kpi_customer to k.customer?.kpi,
                R.string.kpi_attitude to k.attitude?.kpi,
            ).forEach { (label, value) ->
                Row(Modifier.padding(top = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(stringResource(label), modifier = Modifier.weight(0.4f), style = MaterialTheme.typography.bodyMedium)
                    LinearProgressIndicator(
                        progress = { ((value ?: 0.0) / 100.0).toFloat().coerceIn(0f, 1f) },
                        modifier = Modifier.weight(0.45f), color = K.colors.chart1, trackColor = K.colors.border, drawStopIndicator = {},
                    )
                    Mono(fmtNumber(value), color = K.colors.ink, modifier = Modifier.weight(0.15f).padding(start = 8.dp))
                }
            }
        }
    }
}

@Composable
private fun TaskStatsTab(month: YearMonth, onMonth: (YearMonth) -> Unit) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val stats = rememberQuery(ws.id, month, topics = setOf(Topic.TASKS)) {
        if (ws.isAdmin) app.api.getTaskStatistics(ws.id, month = month.toString()).let { it.totals to it.members.orEmpty() }
        else app.api.getMyTaskStatistics(ws.id, month = month.toString()).let { m ->
            com.kairso.app.data.api.generated.TaskStatsTotalsResponse(
                backlog = m.backlog, todo = m.todo, inProgress = m.inProgress, review = m.review, done = m.done, canceled = m.canceled,
                totalTasks = m.totalTasks, totalOverdue = m.totalOverdue, totalLate = m.totalLate, totalBug = m.totalBug, totalEstimation = m.totalEstimation,
            ) to emptyList()
        }
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        item { MonthSwitcher(month, onMonth) }
        item {
            QueryContent(stats) { (t, members) ->
                Column {
                    MetricStrip(
                        listOf(
                            Metric(stringResource(R.string.stats_total_tasks), fmtNumber(t?.totalTasks), K.colors.blue, Solar.Chart),
                            Metric(stringResource(R.string.stats_done), fmtNumber(t?.done), K.colors.green, Solar.CheckCircle),
                            Metric(stringResource(R.string.stats_overdue), fmtNumber(t?.totalOverdue), K.colors.rose, Solar.Danger),
                            Metric(stringResource(R.string.stats_late), fmtHours(t?.totalLate), K.colors.orange, Solar.Clock),
                            Metric(stringResource(R.string.stats_bugs), fmtHours(t?.totalBug), K.colors.pink, Solar.Bug),
                        ),
                    )
                    KCard(Modifier.padding(16.dp)) {
                        StatusBar(listOf(t?.backlog, t?.todo, t?.inProgress, t?.review, t?.done, t?.canceled).map { it ?: 0 })
                    }
                    // Workspace-wide version of the project stats page.
                    if (ws.isAdmin) com.kairso.app.feature.projects.TaskStatsSections(null, t, members)
                    if (members.isNotEmpty()) {
                        SectionHeader(stringResource(R.string.stats_by_member))
                        KCard(Modifier.padding(horizontal = 16.dp)) {
                            members.sortedByDescending { it.totalTasks ?: 0 }.forEachIndexed { i, m ->
                                if (i > 0) KDivider()
                                ListRow(
                                    m.memberName.orEmpty(),
                                    subtitle = "${stringResource(R.string.stats_done)} ${m.done ?: 0}/${m.totalTasks ?: 0} · ${stringResource(R.string.stats_overdue)} ${m.totalOverdue ?: 0} · ${stringResource(R.string.stats_bugs)} ${fmtHours(m.totalBug)}",
                                    leading = { Avatar(m.memberName, url = m.memberAvatar, size = 32.dp, profileId = m.memberId) },
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun AttendanceStatsTab(month: YearMonth, onMonth: (YearMonth) -> Unit) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val stats = rememberQuery(ws.id, month, topics = setOf(Topic.ATTENDANCE)) {
        if (ws.isAdmin || ws.can("attendance.view_all")) app.api.getAttendanceStatistics(ws.id, month = month.toString()).members.orEmpty().map {
            Triple(it.memberName to it.memberAvatar, it.attendanceHours to it.registeredHours, (it.lateDays ?: 0) to (it.earlyLeaveDays ?: 0))
        } else app.api.getMyAttendanceStatistics(ws.id, month = month.toString()).let {
            listOf(Triple(it.memberName to it.memberAvatar, it.attendanceHours to it.registeredHours, (it.lateDays ?: 0) to (it.earlyLeaveDays ?: 0)))
        }
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        item { MonthSwitcher(month, onMonth) }
        item {
            QueryContent(stats) { rows ->
                KCard(Modifier.padding(16.dp)) {
                    if (rows.isEmpty()) EmptyState(stringResource(R.string.analytics_no_data))
                    rows.forEachIndexed { i, (who, hours, days) ->
                        if (i > 0) KDivider()
                        ListRow(
                            who.first.orEmpty(),
                            subtitle = "${stringResource(R.string.cal_stats_hours)} ${fmtHours(hours.first)}/${fmtHours(hours.second)}h · ${stringResource(R.string.cal_stats_late_days)} ${days.first} · ${stringResource(R.string.cal_stats_early_days)} ${days.second}",
                            leading = { Avatar(who.first, url = who.second, size = 32.dp) },
                        )
                    }
                }
            }
        }
    }
}

@Composable
fun MemberBreakdownScreen(memberId: String) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    var monthKey by rememberSaveable { mutableStateOf(YearMonth.now().toString()) }
    val month = YearMonth.parse(monthKey)
    val data = rememberQuery(memberId, monthKey, topics = setOf(Topic.TASKS)) { app.api.getMemberBreakdown(ws.id, memberId, monthKey) }
    val kpi = rememberQuery(memberId, monthKey, ws.kpiOn) { if (!ws.kpiOn) null else runCatching { app.api.getKpi(ws.id, monthKey, memberId).firstOrNull() }.getOrNull() }
    Scaffold(topBar = { KTopBar(kpi.data?.memberName ?: stringResource(R.string.analytics_breakdown), subtitle = stringResource(R.string.analytics_breakdown), onBack = { nav.back() }) }, containerColor = K.colors.bg) { pad ->
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
            item { MonthSwitcher(month) { monthKey = it.toString() } }
            kpi.data?.let { k -> item { KpiCard(k) } }
            item {
                QueryContent(data) { b ->
                    Column {
                        BriefList(stringResource(R.string.analytics_bug_tasks), b.bugTasks.orEmpty())
                        BriefList(stringResource(R.string.analytics_late_tasks), b.completedLateTasks.orEmpty())
                        BriefList(stringResource(R.string.analytics_overdue_tasks), b.overdueTasks.orEmpty())
                        BriefList(stringResource(R.string.analytics_rework_tasks), b.reworkTasks.orEmpty())
                    }
                }
            }
        }
    }
}

@Composable
private fun BriefList(title: String, tasks: List<MemberTaskBrief>) {
    val nav = LocalNav.current
    SectionHeader(title, count = tasks.size)
    if (tasks.isEmpty()) return
    KCard(Modifier.padding(horizontal = 16.dp)) {
        tasks.forEachIndexed { i, t ->
            if (i > 0) KDivider()
            ListRow(
                t.title.orEmpty(),
                subtitle = listOfNotNull(t.code, t.projectName, stringResource(statusLabelRes(t.status?.let { com.kairso.app.data.api.generated.TaskStatus(it) })), fmtDate(t.endDate)).joinToString(" · "),
                trailing = { PriorityTag(priorityLevel(t.priority)) },
                onClick = { nav.task(t.id.orEmpty()) },
            )
        }
    }
}
