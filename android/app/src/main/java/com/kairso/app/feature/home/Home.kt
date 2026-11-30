package com.kairso.app.feature.home

import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.components.IconTile
import com.kairso.app.ui.components.ListRow
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Inbox
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.allMyTasks
import com.kairso.app.data.allProjects
import com.kairso.app.data.api.generated.NotificationResponse
import com.kairso.app.data.api.generated.ProjectOverviewResponse
import com.kairso.app.data.api.generated.TaskResponse
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.dayKey
import com.kairso.app.domain.fmtTime
import com.kairso.app.domain.isClosed
import com.kairso.app.domain.isDueToday
import com.kairso.app.domain.isOverdue
import com.kairso.app.domain.notificationKind
import com.kairso.app.domain.overdueDays
import com.kairso.app.domain.priorityLevel
import com.kairso.app.domain.relativeTime
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Metric
import com.kairso.app.ui.components.MetricStrip
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PriorityTag
import com.kairso.app.ui.components.ProgressRow
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.plainText
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.shell.notificationRoute
import com.kairso.app.ui.theme.Hue
import com.kairso.app.ui.theme.K
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import java.time.LocalDate

private data class HomeData(
    val tasks: List<TaskResponse>,
    val notifications: List<NotificationResponse>,
    val unread: Int,
    val threads: Int,
    val overviews: List<ProjectOverviewResponse>,
    val checkedInAt: String?,
)

fun NotificationResponse.dataMap(): Map<String, String> = data.orEmpty()

@Composable
fun HomeScreen() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val data = rememberQuery(ws.id, topics = setOf(Topic.TASKS, Topic.NOTIFICATIONS, Topic.PROJECTS, Topic.ATTENDANCE, Topic.COMMENTS)) {
        coroutineScope {
            val tasks = async { app.api.allMyTasks(ws.id, archived = false) }
            val notifs = async { app.api.listNotifications(ws.id, limit = 30).items.orEmpty() }
            val unread = async { app.api.getUnreadNotificationCount(ws.id).unreadCount ?: 0 }
            val threads = async { runCatching { app.api.countThreads(ws.id).count ?: 0 }.getOrDefault(0) }
            val overviews = async {
                val ids = app.api.allProjects(ws.id).mapNotNull { it.id }
                if (ids.isEmpty()) emptyList() else app.api.getProjectOverviews(ws.id, ids.joinToString(",")).items.orEmpty()
            }
            val today = dayKey(LocalDate.now())
            val checkIn = async {
                runCatching {
                    app.api.listMyCalendarEvents(ws.id, today, today).firstOrNull()?.sessions.orEmpty()
                        .firstNotNullOfOrNull { it.checkIn?.recordedAt }
                }.getOrNull()
            }
            HomeData(tasks.await(), notifs.await(), unread.await(), threads.await(), overviews.await(), checkIn.await())
        }
    }

    Scaffold(
        topBar = {
            KTopBar(
                ws.workspace?.name ?: stringResource(R.string.home_title),
                subtitle = ws.me?.name?.let { stringResource(R.string.home_greeting, it.substringAfterLast(' ')) },
                showMenu = true,
            )
        },
        containerColor = K.colors.bg,
    ) { pad ->
        PullToRefreshBox(isRefreshing = data.loading && data.data != null, onRefresh = { data.refresh() }, modifier = Modifier.padding(pad)) {
            QueryContent(data) { d ->
                val open = d.tasks.filter { !it.status.isClosed() }
                val overdue = open.filter { it.isOverdue() }.sortedByDescending { it.overdueDays() }
                val dueToday = open.filter { it.isDueToday() }
                val unreadNotifs = d.notifications.filter { it.readAt == null }.take(6)
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(top = 12.dp, bottom = 32.dp)) {
                    item {
                        MetricStrip(
                            listOf(
                                Metric(stringResource(R.string.home_active_tasks), open.size.toString(), K.colors.blue, Solar.CheckSquare) { nav.tab("my-tasks") },
                                Metric(stringResource(R.string.home_overdue), overdue.size.toString(), K.colors.rose, Solar.Danger) { nav.tab("my-tasks") },
                                Metric(stringResource(R.string.home_unread), d.unread.toString(), K.colors.violet, Solar.Inbox) { nav.tab("inbox") },
                                Metric(stringResource(R.string.home_threads), d.threads.toString(), K.colors.cyan, Solar.Chat) { nav.tab("threads") },
                            ),
                        )
                    }
                    item {
                        KCard(Modifier.padding(start = 16.dp, end = 16.dp, top = 10.dp), onClick = { nav.tab("calendar") }) {
                            ListRow(
                                stringResource(R.string.home_attendance),
                                leading = { IconTile(Solar.Clock, K.colors.teal, 36.dp) },
                                trailing = {
                                    Text(
                                        d.checkedInAt?.let { stringResource(R.string.home_checked_in_at_time, fmtTime(it)) } ?: stringResource(R.string.home_not_checked_in),
                                        style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                },
                            )
                        }
                    }
                    item { SectionHeader(stringResource(R.string.home_needs_you), count = overdue.size + dueToday.size + unreadNotifs.size) }
                    item {
                        KCard(Modifier.padding(horizontal = 16.dp)) {
                            val rows = overdue.take(6).map { it to "overdue" } + dueToday.take(4).map { it to "due" }
                            if (rows.isEmpty() && unreadNotifs.isEmpty()) {
                                ListRow(
                                    stringResource(R.string.home_needs_you_empty),
                                    leading = { IconTile(Icons.Default.Check, K.colors.green, 36.dp) },
                                )
                            }
                            rows.forEachIndexed { i, (t, kind) ->
                                if (i > 0) KDivider()
                                ActionRow(
                                    chip = stringResource(if (kind == "overdue") R.string.home_kind_overdue else R.string.home_kind_due),
                                    hue = if (kind == "overdue") K.colors.rose else K.colors.orange,
                                    code = t.code,
                                    title = t.title.orEmpty(),
                                    meta = if (kind == "overdue") pluralStringResource(R.plurals.home_overdue_days, t.overdueDays(), t.overdueDays()) else stringResource(R.string.common_today),
                                    priority = priorityLevel(t.priority),
                                ) { nav.task(t.id.orEmpty()) }
                            }
                            unreadNotifs.forEachIndexed { i, n ->
                                if (i > 0 || rows.isNotEmpty()) KDivider()
                                val kind = notificationKind(n.dataMap()["type"])
                                ActionRow(
                                    chip = stringResource(kind.labelRes),
                                    hue = K.colors.violet,
                                    code = null,
                                    title = n.title.orEmpty(),
                                    meta = relativeTime(n.createdAt),
                                    subtitle = plainText(n.body),
                                ) { notificationRoute(n.dataMap())?.let { nav.go(it) } ?: nav.tab("inbox") }
                            }
                        }
                    }
                    item {
                        SectionHeader(stringResource(R.string.home_projects), count = d.overviews.size, action = {
                            TextButton(onClick = { nav.go("projects") }) { Text(stringResource(R.string.home_all_projects)) }
                        })
                    }
                    item {
                        KCard(Modifier.padding(horizontal = 16.dp)) {
                            if (d.overviews.isEmpty()) EmptyState(stringResource(R.string.projects_empty))
                            d.overviews.forEachIndexed { i, o ->
                                if (i > 0) KDivider()
                                ProjectProgress(o) { nav.project(o.project?.id.orEmpty()) }
                            }
                        }
                    }
                }
            }
        }
    }
}

/** One row of "Needs your attention": [kind chip] [code] [title] [meta] (UI spec ActionableRow). */
@Composable
private fun ActionRow(chip: String, hue: Hue, code: String?, title: String, meta: String, priority: Int? = null, subtitle: String? = null, onClick: () -> Unit) {
    Column(Modifier.fillMaxWidth().clickable(onClick = onClick).heightIn(min = 56.dp).padding(horizontal = 14.dp, vertical = 10.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            Pill(chip, hue)
            if (code != null) Mono(code)
            PriorityTag(priority)
            Spacer(Modifier.weight(1f))
            Text(meta, style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint)
        }
        Text(title, style = MaterialTheme.typography.bodyLarge, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 4.dp))
        if (!subtitle.isNullOrBlank()) Text(subtitle, style = MaterialTheme.typography.bodySmall, color = K.colors.inkMuted, maxLines = 2, overflow = TextOverflow.Ellipsis)
    }
}

@Composable
fun ProjectProgress(o: ProjectOverviewResponse, onClick: () -> Unit) {
    val counts = o.taskStatusCounts
    val total = o.taskCount ?: 0
    val done = (counts?.done ?: 0)
    Row(Modifier.fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 14.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
        Avatar(o.project?.name, url = o.project?.avatar, size = 32.dp, seed = "p:" + o.project?.id)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Row {
                Text(o.project?.name.orEmpty(), style = MaterialTheme.typography.bodyLarge, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                Mono(stringResource(R.string.projects_progress, done, total))
            }
            Spacer(Modifier.width(6.dp))
            ProgressRow(done, total, Modifier.padding(top = 6.dp))
            Text(
                tasksAndMembers(total, o.memberCount ?: 0),
                style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint, modifier = Modifier.padding(top = 4.dp),
            )
        }
    }
}


/** "12 tasks · 4 members", with plural forms for each count. */
@Composable
fun tasksAndMembers(tasks: Int, members: Int): String =
    pluralStringResource(R.plurals.count_tasks, tasks, tasks) + " · " + pluralStringResource(R.plurals.count_members, members, members)
