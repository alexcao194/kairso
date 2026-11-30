package com.kairso.app.feature.tasks

import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.components.SearchField
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.ui.graphics.Color
import com.kairso.app.ui.components.GroupItem
import com.kairso.app.ui.components.KFab
import com.kairso.app.ui.components.PillTabs
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.GanttRow
import com.kairso.app.ui.components.GanttBar
import com.kairso.app.ui.components.Gantt
import com.kairso.app.domain.statusColors
import com.kairso.app.domain.isOverdue
import com.kairso.app.data.api.generated.TaskStatus
import com.kairso.app.data.api.generated.TaskResponse
import androidx.compose.runtime.remember
import androidx.compose.material3.IconButton
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Badge
import androidx.compose.material.icons.filled.Check
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.allMyTasks
import com.kairso.app.data.allProjects
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.isClosed
import com.kairso.app.domain.parseDate
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.OptionsSheet
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.SheetOption
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.K
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import java.time.LocalDate

private data class DueGroup(val key: String, val label: Int, val tasks: List<TaskResponse>)

/** Group by due date like the web's my-tasks page: overdue, today, next 7 days, later, none. */
private fun bucketize(tasks: List<TaskResponse>): List<DueGroup> {
    val today = LocalDate.now()
    val weekEnd = today.plusDays(7)
    val keyOf = { t: TaskResponse ->
        val end = parseDate(t.endDate)
        when {
            end == null -> "none"
            t.status.isClosed() -> "later"
            t.isOverdue() -> "overdue"
            end == today -> "today"
            !end.isAfter(weekEnd) -> "week"
            else -> "later"
        }
    }
    val sorted = tasks.sortedBy { it.endDate ?: "9" }
    return listOf(
        DueGroup("overdue", R.string.due_overdue, sorted.filter { keyOf(it) == "overdue" }),
        DueGroup("today", R.string.due_today, sorted.filter { keyOf(it) == "today" }),
        DueGroup("week", R.string.due_next7, sorted.filter { keyOf(it) == "week" }),
        DueGroup("later", R.string.due_later, sorted.filter { keyOf(it) == "later" }),
        DueGroup("none", R.string.due_none, sorted.filter { keyOf(it) == "none" }),
    ).filter { it.tasks.isNotEmpty() }
}

@Composable
fun MyTasksScreen() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    var tab by rememberSaveable { mutableStateOf("assigned") }
    var view by rememberSaveable { mutableStateOf("list") }
    var query by rememberSaveable { mutableStateOf("") }
    var searching by rememberSaveable { mutableStateOf(false) }
    var projectFilter by rememberSaveable { mutableStateOf<String?>(null) }
    var filterMenu by remember { mutableStateOf(false) }
    var createIn by rememberSaveable { mutableStateOf<String?>(null) }
    var choosingProjectForNew by rememberSaveable { mutableStateOf(false) }

    val data = rememberQuery(ws.id, topics = setOf(Topic.TASKS)) {
        coroutineScope {
            val tasks = async { app.api.allMyTasks(ws.id, archived = false) }
            val projects = async { app.api.allProjects(ws.id) }
            tasks.await() to projects.await()
        }
    }
    val all = data.data?.first.orEmpty()
    val projects = data.data?.second.orEmpty()
    val projectNames = projects.associate { it.id to it.name }
    val list = all
        .filter {
            when (tab) {
                "review" -> it.status == TaskStatus.Review
                "done" -> it.status.isClosed()
                else -> !it.status.isClosed()
            }
        }
        .filter { projectFilter == null || it.projectId == projectFilter }
        .filter { query.isBlank() || it.title.orEmpty().contains(query, true) || it.code.orEmpty().contains(query, true) }

    Scaffold(
        topBar = {
            KTopBar(
                stringResource(R.string.tasks_my_title), showMenu = true,
                actions = {
                    IconButton(onClick = { searching = !searching; if (!searching) query = "" }) { Icon(Solar.Search, stringResource(R.string.common_search)) }
                    Box {
                        IconButton(onClick = { filterMenu = true }) {
                            BadgedBox(badge = { if (projectFilter != null) Badge() }) { Icon(Solar.Filter, stringResource(R.string.tasks_filter_project)) }
                        }
                        DropdownMenu(filterMenu, { filterMenu = false }) {
                            DropdownMenuItem(text = { Text(stringResource(R.string.tasks_filter_all_projects)) }, onClick = { projectFilter = null; filterMenu = false },
                                trailingIcon = { if (projectFilter == null) Icon(Icons.Default.Check, null) })
                            projects.forEach { p ->
                                DropdownMenuItem(text = { Text(p.name.orEmpty()) }, onClick = { projectFilter = p.id; filterMenu = false },
                                    trailingIcon = { if (projectFilter == p.id) Icon(Icons.Default.Check, null) })
                            }
                        }
                    }
                    IconButton(onClick = { view = if (view == "list") "timeline" else "list" }) {
                        Icon(if (view == "list") Solar.Timeline else Solar.List, stringResource(if (view == "list") R.string.view_timeline else R.string.view_list))
                    }
                },
            )
        },
        floatingActionButton = {
            KFab(stringResource(R.string.tasks_new)) { choosingProjectForNew = true }
        },
    ) { pad ->
        Column(Modifier.padding(pad).fillMaxSize()) {
            val counts = mapOf("assigned" to all.count { !it.status.isClosed() }, "review" to all.count { it.status == TaskStatus.Review })
            if (searching) {
                SearchField(query, { query = it }, stringResource(R.string.tasks_search_hint), Modifier.padding(start = 16.dp, end = 16.dp, top = 4.dp))
            }
            PillTabs(
                listOf("assigned" to stringResource(R.string.tasks_tab_assigned), "review" to stringResource(R.string.tasks_tab_review), "done" to stringResource(R.string.tasks_tab_done)),
                selected = tab, onSelect = { tab = it }, counts = counts,
            )
            PullToRefreshBox(isRefreshing = data.loading && data.data != null, onRefresh = { data.refresh() }) {
                QueryContent(data) {
                    if (view == "timeline") {
                        val rows = list.filter { it.startDate != null || it.endDate != null }.sortedBy { parseDate(it.startDate) ?: parseDate(it.endDate) }.map { t ->
                            val s = parseDate(t.startDate) ?: parseDate(t.endDate)!!
                            val e = parseDate(t.endDate) ?: s
                            val c = statusColors(K.colors, t.status).dot
                            GanttRow(t.id.orEmpty(), t.title.orEmpty(), t.code, c, listOf(GanttBar(s, maxOf(s, e), c))) { nav.task(t.id.orEmpty()) }
                        }
                        Gantt(rows) { EmptyState(stringResource(R.string.timeline_none_tasks)) }
                    } else {
                        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp)) {
                            if (list.isEmpty()) item { EmptyState(stringResource(R.string.tasks_empty), icon = Solar.CheckCircle) }
                            bucketize(list).forEach { g ->
                                item(key = "h" + g.key) {
                                    SectionHeader(stringResource(g.label), count = g.tasks.size, modifier = Modifier.padding(bottom = 4.dp))
                                }
                                itemsIndexed(g.tasks, key = { _, t -> t.id.orEmpty() }) { i, t ->
                                    GroupItem(i, g.tasks.size) {
                                        TaskRow(t, projectName = if (projectFilter == null) projectNames[t.projectId] else null) { nav.task(t.id.orEmpty()) }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (choosingProjectForNew) {
        OptionsSheet(
            stringResource(R.string.tasks_filter_project),
            projects.map { SheetOption(it.id.orEmpty(), it.name.orEmpty()) },
            onDismiss = { choosingProjectForNew = false },
            onSelect = { createIn = it },
        )
    }
    createIn?.let { pid ->
        CreateTaskSheet(ws.id, pid, onDismiss = { createIn = null }, onCreated = { nav.task(it.id.orEmpty()) })
    }
}
