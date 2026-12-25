package com.kairso.app.feature.projects

import com.kairso.app.ui.icons.Solar
import androidx.compose.foundation.lazy.itemsIndexed
import com.kairso.app.feature.tasks.StatusRing
import com.kairso.app.ui.components.SearchField
import com.kairso.app.ui.components.GroupItem
import com.kairso.app.ui.components.KTab
import com.kairso.app.ui.components.KFab
import com.kairso.app.feature.home.tasksAndMembers
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.PrimaryScrollableTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import com.kairso.app.ui.components.GanttRow
import com.kairso.app.ui.components.GanttBar
import com.kairso.app.ui.components.Gantt
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.allModules
import com.kairso.app.data.allProjectTasks
import com.kairso.app.data.allProjects
import com.kairso.app.data.api.generated.CreateProjectRequest
import com.kairso.app.data.api.generated.ModuleResponse
import com.kairso.app.data.api.generated.TaskResponse
import com.kairso.app.data.api.generated.TaskStatus
import com.kairso.app.data.api.generated.UpdateTaskRequest
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.PRIORITY_LEVELS
import com.kairso.app.domain.TASK_STATUSES
import com.kairso.app.domain.fmtHours
import com.kairso.app.domain.parseDate
import com.kairso.app.domain.priorityLabelRes
import com.kairso.app.domain.priorityLevel
import com.kairso.app.domain.statusColors
import com.kairso.app.domain.statusLabelRes
import com.kairso.app.feature.home.ProjectProgress
import com.kairso.app.feature.tasks.CreateTaskSheet
import com.kairso.app.feature.tasks.GroupHeader
import com.kairso.app.feature.tasks.StatusPicker
import com.kairso.app.feature.tasks.TaskRow
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.StatusDot
import com.kairso.app.ui.components.TextFieldDialog
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.K
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope

@Composable
fun ProjectsScreen() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val actions = rememberActions()
    var creating by remember { mutableStateOf(false) }
    val data = rememberQuery(ws.id, topics = setOf(Topic.PROJECTS, Topic.TASKS)) {
        val ids = app.api.allProjects(ws.id).mapNotNull { it.id }
        if (ids.isEmpty()) emptyList() else app.api.getProjectOverviews(ws.id, ids.joinToString(",")).items.orEmpty()
    }
    Scaffold(
        topBar = { KTopBar(stringResource(R.string.projects_title), onBack = { nav.back() }) },
        floatingActionButton = {
            KFab(stringResource(R.string.projects_new)) { creating = true }
        },
        containerColor = K.colors.bg,
    ) { pad ->
        PullToRefreshBox(isRefreshing = data.loading && data.data != null, onRefresh = { data.refresh() }, modifier = Modifier.padding(pad)) {
            QueryContent(data) { list ->
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp, 12.dp, 16.dp, 96.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (list.isEmpty()) item { EmptyState(stringResource(R.string.projects_empty), icon = Solar.Widget) }
                    items(list, key = { it.project?.id.orEmpty() }) { o ->
                        KCard { ProjectProgress(o) { nav.project(o.project?.id.orEmpty()) } }
                    }
                }
            }
        }
    }
    if (creating) TextFieldDialog(stringResource(R.string.projects_new), stringResource(R.string.common_name), onDismiss = { creating = false }) { name ->
        actions.run {
            val p = app.api.createProject(ws.id, CreateProjectRequest(name = name))
            app.realtime.invalidate(Topic.PROJECTS)
            nav.project(p.id.orEmpty())
        }
    }
}

private val PROJECT_TABS = listOf(
    "tasks" to R.string.project_tab_tasks,
    "board" to R.string.project_tab_board,
    "timeline" to R.string.project_tab_timeline,
    "modules" to R.string.project_tab_modules,
    "feedback" to R.string.project_tab_feedback,
    "stats" to R.string.project_tab_stats,
    "resources" to R.string.project_tab_resources,
    "settings" to R.string.project_tab_settings,
)

/** Tasks and modules of one project, shared by the tasks, board and timeline tabs. */
class ProjectData(val tasks: List<TaskResponse>, val modules: List<ModuleResponse>)

@Composable
fun ProjectScreen(projectId: String, initialTab: String) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    var tab by rememberSaveable { mutableStateOf(initialTab) }
    val overview = rememberQuery(projectId, topics = setOf(Topic.PROJECTS)) {
        app.api.getProjectOverviews(ws.id, projectId).items?.firstOrNull()
    }
    val feedbackSummary = rememberQuery(projectId, topics = setOf(Topic.FEEDBACK)) {
        runCatching { app.api.getFeedbackSummary(ws.id, projectId).pendingCount ?: 0 }.getOrDefault(0)
    }
    val o = overview.data
    Scaffold(
        topBar = {
            Column {
                KTopBar(
                    o?.project?.name ?: stringResource(R.string.projects_title),
                    subtitle = o?.let { tasksAndMembers(it.taskCount ?: 0, it.memberCount ?: 0) },
                    onBack = { nav.back() },
                )
                PrimaryScrollableTabRow(selectedTabIndex = PROJECT_TABS.indexOfFirst { it.first == tab }.coerceAtLeast(0), containerColor = MaterialTheme.colorScheme.background, contentColor = MaterialTheme.colorScheme.onSurface, edgePadding = 8.dp) {
                    PROJECT_TABS.forEach { (key, label) ->
                        val badge = if (key == "feedback") feedbackSummary.data ?: 0 else 0
                        KTab(tab == key, onClick = { tab = key }, text = { Text(stringResource(label) + if (badge > 0) " ($badge)" else "") })
                    }
                }
            }
        },
        containerColor = K.colors.bg,
    ) { pad ->
        Box(Modifier.padding(pad).fillMaxSize()) {
            when (tab) {
                "tasks", "board", "timeline" -> {
                    val data = rememberQuery(projectId, topics = setOf(Topic.TASKS, Topic.MODULES)) {
                        coroutineScope {
                            val t = async { app.api.allProjectTasks(ws.id, projectId, archived = null) }
                            val m = async { app.api.allModules(projectId) }
                            ProjectData(t.await(), m.await())
                        }
                    }
                    QueryContent(data) { d ->
                        when (tab) {
                            "tasks" -> ProjectTasksTab(projectId, d) { data.refresh() }
                            "board" -> BoardTab(d) { data.refresh() }
                            else -> TimelineTab(d)
                        }
                    }
                }
                "modules" -> ModulesTab(projectId)
                "feedback" -> FeedbackTab(projectId)
                "stats" -> StatsTab(projectId)
                "resources" -> ProjectResourcesTab(projectId)
                "settings" -> ProjectSettingsTab(projectId, o?.project)
            }
        }
    }
}

@Composable
private fun ProjectTasksTab(projectId: String, d: ProjectData, refresh: () -> Unit) {
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    var query by rememberSaveable { mutableStateOf("") }
    var groupBy by rememberSaveable { mutableStateOf("status") }
    var showArchived by rememberSaveable { mutableStateOf(false) }
    var creating by remember { mutableStateOf(false) }
    val moduleNames = d.modules.associate { it.id to it.name }
    val filtered = d.tasks
        .filter { it.parentId == null || query.isNotBlank() }
        .filter { showArchived == (it.archived == true) }
        .filter { query.isBlank() || it.title.orEmpty().contains(query, true) || it.code.orEmpty().contains(query, true) }
    Scaffold(
        contentWindowInsets = androidx.compose.foundation.layout.WindowInsets(0),
        floatingActionButton = {
            KFab(stringResource(R.string.tasks_new)) { creating = true }
        },
        containerColor = K.colors.bg,
    ) { pad ->
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp)) {
            item {
                SearchField(query, { query = it }, stringResource(R.string.tasks_search_hint), Modifier.padding(start = 16.dp, end = 16.dp, top = 12.dp))
                // "Nhóm theo" picks one of three; "Lưu trữ" is a separate on/off filter. Labelled and split
                // apart, two lit chips no longer look like a bug.
                Row(
                    Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 8.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(stringResource(R.string.tasks_group_by), style = MaterialTheme.typography.labelMedium, color = K.colors.inkMuted)
                    listOf("status" to R.string.tasks_group_status, "module" to R.string.tasks_group_module, "priority" to R.string.tasks_group_priority).forEach { (k, l) ->
                        FilterChip(groupBy == k, onClick = { groupBy = k }, label = { Text(stringResource(l)) })
                    }
                    Box(Modifier.width(1.dp).height(24.dp).background(K.colors.border))
                    FilterChip(
                        showArchived, onClick = { showArchived = !showArchived }, label = { Text(stringResource(R.string.tasks_tab_archived)) },
                        leadingIcon = { Icon(Solar.Archive, null, Modifier.size(16.dp)) },
                    )
                }
            }
            val groups: List<Triple<String, String, List<TaskResponse>>> = when (groupBy) {
                "module" -> (d.modules.map { it.id to it.name.orEmpty() } + (null to "")).mapNotNull { (id, name) ->
                    val l = filtered.filter { it.moduleId == id }
                    if (l.isEmpty()) null else Triple(id ?: "none", name, l)
                }
                "priority" -> (PRIORITY_LEVELS.map<Int, Int?> { it } + listOf<Int?>(null)).mapNotNull { lvl ->
                    val l = filtered.filter { priorityLevel(it.priority) == lvl }
                    if (l.isEmpty()) null else Triple("p$lvl", "", l)
                }
                else -> TASK_STATUSES.mapNotNull { s ->
                    val l = filtered.filter { it.status == s }
                    if (l.isEmpty()) null else Triple(s.value, "", l)
                }
            }
            if (groups.isEmpty()) item { EmptyState(stringResource(R.string.tasks_empty)) }
            groups.forEach { (key, name, list) ->
                item(key = "h$key") {
                    val title = when (groupBy) {
                        "module" -> if (key == "none") stringResource(R.string.tasks_no_module) else name
                        "priority" -> stringResource(priorityLabelRes(key.removePrefix("p").toIntOrNull()))
                        else -> stringResource(statusLabelRes(TaskStatus(key)))
                    }
                    GroupHeader(
                        title, list.size, stringResource(R.string.common_hours_short, fmtHours(list.sumOf { it.estimation ?: 0 })),
                        leading = if (groupBy == "status") ({ StatusRing(TaskStatus(key), 16.dp) }) else null,
                    )
                }
                itemsIndexed(list, key = { _, t -> "t" + t.id }) { i, t ->
                    GroupItem(i, list.size) {
                        TaskRow(t, moduleName = if (groupBy != "module") moduleNames[t.moduleId] else null) { nav.task(t.id.orEmpty()) }
                    }
                }
            }
        }
    }
    if (creating) CreateTaskSheet(ws.id, projectId, onDismiss = { creating = false }, modules = d.modules) { refresh() }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun BoardTab(d: ProjectData, refresh: () -> Unit) {
    val app = LocalApp.current
    val nav = LocalNav.current
    val actions = rememberActions()
    var moving by remember { mutableStateOf<TaskResponse?>(null) }
    val open = d.tasks.filter { it.archived != true && it.parentId == null }
    LazyRow(Modifier.fillMaxSize(), contentPadding = PaddingValues(12.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        items(TASK_STATUSES, key = { it.value }) { status ->
            val list = open.filter { it.status == status }
            val c = statusColors(K.colors, status)
            Column(Modifier.width(290.dp).fillMaxHeight().clip(MaterialTheme.shapes.large).background(MaterialTheme.colorScheme.surfaceContainer)) {
                Row(Modifier.fillMaxWidth().padding(start = 14.dp, end = 14.dp, top = 14.dp, bottom = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                    StatusRing(status, 16.dp)
                    Spacer(Modifier.width(8.dp))
                    Text(stringResource(statusLabelRes(status)), style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
                    Text(list.size.toString(), style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                LazyColumn(contentPadding = PaddingValues(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (list.isEmpty()) item { Text(stringResource(R.string.board_empty_column), color = K.colors.inkFaint, modifier = Modifier.padding(8.dp)) }
                    items(list, key = { it.id.orEmpty() }) { t ->
                        KCard(Modifier.fillMaxWidth().combinedClickable(onClick = { nav.task(t.id.orEmpty()) }, onLongClick = { moving = t })) {
                            TaskRow(t) { nav.task(t.id.orEmpty()) }
                        }
                    }
                }
            }
        }
    }
    moving?.let { t ->
        StatusPicker(t.status, { moving = null }) { s ->
            actions.run {
                app.api.updateTask(t.id.orEmpty(), UpdateTaskRequest(status = s))
                refresh()
            }
        }
    }
}

/** Timeline: the project's dated tasks on a Gantt chart, like the web's timeline page. */
@Composable
private fun TimelineTab(d: ProjectData) {
    val nav = LocalNav.current
    val tasks = d.tasks.filter { it.archived != true }
    val dated = tasks.filter { it.startDate != null || it.endDate != null }
        .sortedBy { parseDate(it.startDate) ?: parseDate(it.endDate) }
    val rows = dated.map { t ->
        val s = parseDate(t.startDate) ?: parseDate(t.endDate)!!
        val e = parseDate(t.endDate) ?: s
        val c = statusColors(K.colors, t.status).dot
        GanttRow(t.id.orEmpty(), t.title.orEmpty(), t.code, c, listOf(GanttBar(s, maxOf(s, e), c))) { nav.task(t.id.orEmpty()) }
    }
    val unscheduled = tasks.size - dated.size
    Gantt(
        rows,
        banner = if (unscheduled > 0) ({
            Text(
                pluralStringResource(R.plurals.timeline_unscheduled, unscheduled, unscheduled),
                style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp),
            )
        }) else null,
    ) { EmptyState(stringResource(R.string.timeline_none_tasks)) }
}
