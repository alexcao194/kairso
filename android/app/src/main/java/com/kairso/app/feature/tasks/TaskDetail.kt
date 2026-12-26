package com.kairso.app.feature.tasks

import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.components.KTab
import androidx.compose.ui.res.pluralStringResource
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.clickable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Archive
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Link
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.PrimaryScrollableTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.PickedFile
import com.kairso.app.data.allModules
import com.kairso.app.data.allProjectTasks
import com.kairso.app.data.api.ApiException
import com.kairso.app.data.api.generated.AssignTaskFaultHolderRequest
import com.kairso.app.data.api.generated.AssignTaskWorkerRequest
import com.kairso.app.data.api.generated.CreateTaskAttachmentRequest
import com.kairso.app.data.api.generated.CreateTaskCommentAttachment
import com.kairso.app.data.api.generated.CreateTaskCommentRequest
import com.kairso.app.data.api.generated.TaskResponse
import com.kairso.app.data.api.generated.UpdateTaskCommentRequest
import com.kairso.app.data.readPicked
import com.kairso.app.data.realtime.Topic
import com.kairso.app.data.upload
import com.kairso.app.domain.feedbackStatusHue
import com.kairso.app.domain.feedbackStatusRes
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.fmtHours
import com.kairso.app.domain.formatBytes
import com.kairso.app.domain.isOverdue
import com.kairso.app.domain.isoDate
import com.kairso.app.domain.parseDate
import com.kairso.app.domain.priorityLevel
import com.kairso.app.domain.priorityToApi
import com.kairso.app.domain.relativeTime
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.DatePickDialog
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.ErrorState
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.LabelChip
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LoadingBox
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.MarkdownText
import com.kairso.app.ui.components.MemberPickerSheet
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.MultiSelectSheet
import com.kairso.app.ui.components.OptionsSheet
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PriorityTag
import com.kairso.app.ui.components.PropertyRow
import com.kairso.app.ui.components.SheetOption
import com.kairso.app.ui.components.StatusChip
import com.kairso.app.ui.components.TextFieldDialog
import com.kairso.app.ui.components.copyText
import com.kairso.app.ui.components.openUrl
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.K
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.JsonElement

/** Everything the detail screen shows besides the comments. */
private data class TaskBundle(
    val task: TaskResponse,
    val projectName: String?,
    val modules: List<com.kairso.app.data.api.generated.ModuleResponse>,
    val labels: List<com.kairso.app.data.api.generated.TaskLabelResponse>,
    val subtasks: List<TaskResponse>,
    val parent: TaskResponse?,
)

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun TaskDetailScreen(taskId: String) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val ctx = LocalContext.current
    val actions = rememberActions()

    val bundle = rememberQuery(taskId, topics = setOf(Topic.TASKS, Topic.LABELS, Topic.MODULES)) {
        val task = app.api.getTask(taskId)
        val pid = task.projectId.orEmpty()
        coroutineScope {
            val modules = async { runCatching { app.api.allModules(pid) }.getOrDefault(emptyList()) }
            val labels = async { runCatching { app.api.listTaskLabels(ws.id, pid, limit = 200).items.orEmpty() }.getOrDefault(emptyList()) }
            val subtasks = async { runCatching { app.api.allProjectTasks(ws.id, pid, archived = null, parentId = taskId) }.getOrDefault(emptyList()) }
            val parent = async { task.parentId?.let { runCatching { app.api.getTask(it) }.getOrNull() } }
            val project = async { runCatching { app.api.getProjectOverviews(ws.id, pid).items?.firstOrNull()?.project?.name }.getOrNull() }
            TaskBundle(task, project.await(), modules.await(), labels.await(), subtasks.await(), parent.await())
        }
    }
    val comments = rememberQuery(taskId, topics = setOf(Topic.COMMENTS)) { app.api.listTaskComments(taskId) }

    var tab by rememberSaveable { mutableIntStateOf(0) }
    var menu by remember { mutableStateOf(false) }
    var sheet by remember { mutableStateOf<String?>(null) }
    var confirmDelete by remember { mutableStateOf(false) }

    /** PATCH with explicit nulls (the API tells "not sent" from "null" to clear a field). */
    fun patch(vararg fields: Pair<String, Any?>) = actions.run {
        val body = JsonObject(fields.associate { (k, v) ->
            k to when (v) {
                null -> JsonNull
                is String -> JsonPrimitive(v)
                is Number -> JsonPrimitive(v)
                is Boolean -> JsonPrimitive(v)
                is JsonElement -> v
                else -> JsonPrimitive(v.toString())
            }
        })
        app.client.sendRaw("PATCH", "/v1/tasks/${app.client.seg(taskId)}", body)
        bundle.refresh()
        app.realtime.invalidate(Topic.TASKS)
    }

    val b = bundle.data
    val t = b?.task

    Scaffold(
        topBar = {
            KTopBar(
                t?.code ?: stringResource(R.string.task_title),
                subtitle = b?.projectName,
                onBack = { nav.back() },
                actions = {
                    if (t != null) {
                        IconButton(onClick = { menu = true }) { Icon(Solar.MenuDots, stringResource(R.string.common_more)) }
                        DropdownMenu(menu, { menu = false }) {
                            DropdownMenuItem(
                                text = { Text(stringResource(R.string.task_copy_link)) }, leadingIcon = { Icon(Solar.Link, null) },
                                onClick = {
                                    menu = false
                                    copyText(ctx, "${app.session.current.serverUrl}/projects/${t.projectId}/tasks/${t.id}?ws=${ws.id}")
                                },
                            )
                            DropdownMenuItem(
                                text = { Text(stringResource(if (t.archived == true) R.string.task_unarchive else R.string.task_archive)) },
                                leadingIcon = { Icon(if (t.archived == true) Solar.ArchiveUp else Solar.Archive, null) },
                                onClick = { menu = false; patch("archived" to (t.archived != true)) },
                            )
                            DropdownMenuItem(
                                text = { Text(stringResource(R.string.common_delete), color = K.colors.danger) },
                                leadingIcon = { Icon(Solar.Trash, null, tint = K.colors.danger) },
                                onClick = { menu = false; confirmDelete = true },
                            )
                        }
                    }
                },
            )
        },
        bottomBar = { if (t != null && tab == 0) CommentComposer(taskId) { comments.refresh() } },
        containerColor = K.colors.surface,
    ) { pad ->
        when {
            b == null && bundle.error is ApiException && (bundle.error as ApiException).status == 404 ->
                EmptyState(stringResource(R.string.task_not_found), modifier = Modifier.padding(pad))
            b == null && bundle.error != null -> ErrorState(bundle.error, onRetry = { bundle.refresh() }, modifier = Modifier.padding(pad))
            b == null || t == null -> LoadingBox(Modifier.padding(pad))
            else -> LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
                item {
                    Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        b.parent?.let { p ->
                            Row(Modifier.clickable { nav.task(p.id.orEmpty()) }, verticalAlignment = Alignment.CenterVertically) {
                                Text(stringResource(R.string.task_parent) + ": ", style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint)
                                Mono(p.code.orEmpty(), color = K.colors.accentInk)
                                Text(" " + p.title.orEmpty(), style = MaterialTheme.typography.bodySmall, color = K.colors.inkMuted, maxLines = 1)
                            }
                        }
                        Text(t.title.orEmpty(), style = MaterialTheme.typography.titleLarge, modifier = Modifier.clickable { sheet = "title" })
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Surface(onClick = { sheet = "status" }, color = K.colors.surface) { StatusChip(t.status) }
                            Surface(onClick = { sheet = "priority" }, color = K.colors.surface) {
                                val lvl = priorityLevel(t.priority)
                                if (lvl != null) PriorityTag(lvl, showLabel = true) else Pill(stringResource(R.string.priority_none), K.colors.blue)
                            }
                            if (t.isOverdue()) Pill(stringResource(R.string.task_overdue), K.colors.rose, dot = true)
                            if (t.archived == true) Pill(stringResource(R.string.tasks_tab_archived), K.colors.amber)
                            if ((t.linkedFeedbackCount ?: 0) > 0) Pill(pluralStringResource(R.plurals.task_feedback_linked, t.linkedFeedbackCount ?: 0, t.linkedFeedbackCount ?: 0), K.colors.pink)
                        }
                    }
                    KDivider()
                    PropertyRow(stringResource(R.string.task_workers), onClick = { sheet = "workers" }) {
                        val w = t.workers.orEmpty()
                        if (w.isEmpty()) Text(stringResource(R.string.task_unassigned), color = K.colors.inkFaint)
                        w.take(3).forEach { Avatar(it.user?.name, url = it.user?.avatar, size = 24.dp) }
                        if (w.size == 1) Text(w[0].user?.name.orEmpty(), maxLines = 1)
                        if (w.size > 3) Text("+${w.size - 3}", color = K.colors.inkFaint)
                    }
                    PropertyRow(stringResource(R.string.task_fault_holders), onClick = { sheet = "faults" }) {
                        val f = t.faultHolders.orEmpty()
                        if (f.isEmpty()) Text("—", color = K.colors.inkFaint)
                        f.take(3).forEach { Avatar(it.user?.name, url = it.user?.avatar, size = 24.dp) }
                        if (f.size == 1) Text(f[0].user?.name.orEmpty(), maxLines = 1)
                    }
                    PropertyRow(stringResource(R.string.task_module), onClick = { sheet = "module" }) {
                        Text(b.modules.firstOrNull { it.id == t.moduleId }?.name ?: "—", color = if (t.moduleId == null) K.colors.inkFaint else K.colors.ink)
                    }
                    PropertyRow(stringResource(R.string.task_labels), onClick = { sheet = "labels" }) {
                        val l = t.labels.orEmpty()
                        if (l.isEmpty()) Text("—", color = K.colors.inkFaint)
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(4.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            l.forEach { LabelChip(it.name, it.color) }
                        }
                    }
                    PropertyRow(stringResource(R.string.task_start), onClick = { sheet = "start" }) { Mono(fmtDate(t.startDate), color = K.colors.ink, size = 14) }
                    PropertyRow(stringResource(R.string.task_due), onClick = { sheet = "due" }) {
                        Mono(fmtDate(t.endDate), color = if (t.isOverdue()) K.colors.danger else K.colors.ink, size = 14)
                    }
                    PropertyRow(stringResource(R.string.task_estimate), onClick = { sheet = "estimate" }) {
                        Mono(if ((t.estimation ?: 0) > 0) stringResource(R.string.common_hours_short, fmtHours(t.estimation)) else "—", color = K.colors.ink, size = 14)
                    }
                    if ((t.returnCount ?: 0) > 0) PropertyRow(stringResource(R.string.task_returns)) { Mono("${t.returnCount}", color = K.colors.danger, size = 14) }
                    KDivider()
                    Column(Modifier.fillMaxWidth().clickable { sheet = "description" }.padding(16.dp)) {
                        Text(stringResource(R.string.task_description), style = MaterialTheme.typography.labelMedium, color = K.colors.inkFaint)
                        Spacer(Modifier.size(6.dp))
                        if (t.description.isNullOrBlank()) Text(stringResource(R.string.task_description_empty), color = K.colors.inkFaint)
                        else MarkdownText(t.description)
                    }
                    KDivider()
                    val tabs = listOf(
                        stringResource(R.string.task_comments) + (comments.data?.size?.let { " $it" } ?: ""),
                        stringResource(R.string.task_subtasks) + " ${b.subtasks.size}",
                        stringResource(R.string.task_attachments),
                        stringResource(R.string.common_history),
                        stringResource(R.string.task_feedback),
                    )
                    PrimaryScrollableTabRow(selectedTabIndex = tab, containerColor = MaterialTheme.colorScheme.background, contentColor = MaterialTheme.colorScheme.onSurface, edgePadding = 8.dp) {
                        tabs.forEachIndexed { i, label -> KTab(tab == i, onClick = { tab = i }, text = { Text(label) }) }
                    }
                }
                when (tab) {
                    0 -> {
                        val list = comments.data
                        if (list == null) item { LoadingBox() }
                        else if (list.isEmpty()) item { EmptyState(stringResource(R.string.task_no_comments)) }
                        else items(list, key = { it.id.orEmpty() }) { c -> CommentItem(taskId, c) { comments.refresh() } }
                    }
                    1 -> {
                        items(b.subtasks, key = { it.id.orEmpty() }) { s ->
                            TaskRow(s) { nav.task(s.id.orEmpty()) }
                            KDivider(start = 16.dp)
                        }
                        item {
                            if (b.subtasks.isEmpty()) EmptyState(stringResource(R.string.task_no_subtasks))
                            TextButton(onClick = { sheet = "subtask" }, modifier = Modifier.padding(horizontal = 8.dp)) {
                                Icon(Solar.Add, null); Spacer(Modifier.width(6.dp)); Text(stringResource(R.string.task_add_subtask))
                            }
                        }
                    }
                    2 -> item { AttachmentsTab(taskId) }
                    3 -> item { HistoryTab(taskId) }
                    4 -> item { TaskFeedbackTab(taskId) }
                }
            }
        }
    }

    if (t != null) when (sheet) {
        "title" -> TextFieldDialog(stringResource(R.string.common_title), stringResource(R.string.common_title), t.title.orEmpty(), onDismiss = { sheet = null }) { patch("title" to it) }
        "description" -> TextFieldDialog(stringResource(R.string.task_description), stringResource(R.string.task_description), t.description.orEmpty(), multiline = true, onDismiss = { sheet = null }) {
            patch("description" to it.ifBlank { null })
        }
        "estimate" -> TextFieldDialog(stringResource(R.string.task_estimate), stringResource(R.string.task_estimate_hours), (t.estimation ?: 0).toString(), keyboard = KeyboardType.Number, onDismiss = { sheet = null }) {
            patch("estimation" to (it.toIntOrNull() ?: 0))
        }
        "status" -> StatusPicker(t.status, { sheet = null }) { patch("status" to it.value) }
        "priority" -> PriorityPicker(priorityLevel(t.priority), { sheet = null }) { patch("priority" to priorityToApi(it)) }
        "start" -> DatePickDialog(parseDate(t.startDate), { sheet = null }, onClear = { patch("startDate" to null) }) { patch("startDate" to isoDate(it)) }
        "due" -> DatePickDialog(parseDate(t.endDate), { sheet = null }, onClear = { patch("endDate" to null) }) { patch("endDate" to isoDate(it)) }
        "module" -> OptionsSheet(
            stringResource(R.string.task_module),
            listOf(SheetOption<String?>(null, stringResource(R.string.tasks_no_module))) + b.modules.map { SheetOption<String?>(it.id, it.name.orEmpty()) },
            selected = t.moduleId, onDismiss = { sheet = null }, onSelect = { patch("moduleId" to it) },
        )
        "labels" -> MultiSelectSheet(
            stringResource(R.string.task_labels),
            b.labels.map { SheetOption(it.id.orEmpty(), it.name.orEmpty(), leading = { LabelChip(it.name, it.color) }) },
            initial = t.labels.orEmpty().mapNotNull { it.id }.toSet(),
            onDismiss = { sheet = null },
        ) { chosen ->
            val before = t.labels.orEmpty().mapNotNull { it.id }.toSet()
            actions.run {
                (chosen - before).forEach { app.api.attachLabelToTask(taskId, it) }
                (before - chosen).forEach { app.api.detachLabelFromTask(taskId, it) }
                bundle.refresh()
            }
        }
        "workers" -> PeopleSheet(
            title = stringResource(R.string.task_workers),
            people = t.workers.orEmpty().map { Triple(it.user?.id.orEmpty(), it.user?.name, it.user?.avatar) to it.weight },
            addLabel = stringResource(R.string.task_add_worker),
            onDismiss = { sheet = null },
            onAdd = { uid -> actions.run { app.api.assignWorkerToTask(taskId, uid, AssignTaskWorkerRequest()); bundle.refresh() } },
            onRemove = { uid -> actions.run { app.api.removeWorkerFromTask(taskId, uid); bundle.refresh() } },
        )
        "faults" -> PeopleSheet(
            title = stringResource(R.string.task_fault_holders),
            people = t.faultHolders.orEmpty().map { Triple(it.user?.id.orEmpty(), it.user?.name, it.user?.avatar) to it.weight },
            addLabel = stringResource(R.string.task_add_fault_holder),
            onDismiss = { sheet = null },
            onAdd = { uid -> actions.run { app.api.assignFaultHolderToTask(taskId, uid, AssignTaskFaultHolderRequest()); bundle.refresh() } },
            onRemove = { uid -> actions.run { app.api.removeFaultHolderFromTask(taskId, uid); bundle.refresh() } },
        )
        "subtask" -> CreateTaskSheet(ws.id, t.projectId.orEmpty(), onDismiss = { sheet = null }, parentId = taskId, modules = b.modules, initialModuleId = t.moduleId) { bundle.refresh() }
    }
    if (confirmDelete) ConfirmDialog(stringResource(R.string.task_delete_confirm), onDismiss = { confirmDelete = false }, onConfirm = {
        actions.run { app.api.deleteTask(taskId); app.realtime.invalidate(Topic.TASKS); nav.back() }
    })
}

/** Current people on the task with remove buttons, plus "add" through the member picker. */
@Composable
private fun PeopleSheet(
    title: String,
    people: List<Pair<Triple<String, String?, String?>, Int?>>,
    addLabel: String,
    onDismiss: () -> Unit,
    onAdd: (String) -> Unit,
    onRemove: (String) -> Unit,
) {
    val nav = LocalNav.current
    var picking by remember { mutableStateOf(false) }
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 16.dp)) {
            Text(title, style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
            people.forEach { (p, weight) ->
                ListRow(
                    p.second.orEmpty(),
                    subtitle = weight?.takeIf { it > 0 }?.let { stringResource(R.string.task_weight, it) },
                    leading = {
                        Avatar(
                            p.second, url = p.third, size = 32.dp,
                            modifier = Modifier.clip(CircleShape).clickable(onClickLabel = stringResource(R.string.profile_view_of, p.second.orEmpty())) { onDismiss(); nav.profile(p.first) },
                        )
                    },
                    trailing = { IconButton(onClick = { onRemove(p.first) }) { Icon(Icons.Default.Close, stringResource(R.string.common_delete)) } },
                )
            }
            ListRow(addLabel, leading = { Icon(Solar.Add, null, tint = K.colors.accent) }, onClick = { picking = true })
        }
    }
    if (picking) MemberPickerSheet(addLabel, excludeIds = people.map { it.first.first }.toSet(), onDismiss = { picking = false }) { id, _ -> onAdd(id) }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun CommentItem(taskId: String, c: com.kairso.app.data.api.generated.TaskCommentResponse, onChanged: () -> Unit) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    val mine = c.authorId == ws.me?.id
    var menu by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf(false) }
    Row(
        Modifier.fillMaxWidth().combinedClickable(onClick = {}, onLongClick = { if (mine) menu = true }).padding(horizontal = 16.dp, vertical = 10.dp),
    ) {
        Avatar(c.authorName, url = c.authorAvatar, size = 30.dp, profileId = c.authorId)
        Spacer(Modifier.width(10.dp))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(c.authorName.orEmpty(), style = MaterialTheme.typography.labelLarge)
                Spacer(Modifier.width(6.dp))
                Text(relativeTime(c.createdAt), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint)
                if (c.updatedAt != null && c.updatedAt != c.createdAt) Text(" · " + stringResource(R.string.task_comment_edited), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint)
            }
            MarkdownText(c.content, Modifier.padding(top = 2.dp))
            c.attachments.orEmpty().forEach { a ->
                Row(Modifier.clickable { openUrl(ctx, a.fileUrl) }.padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    Icon(Solar.File, null, tint = K.colors.accent, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(4.dp))
                    Text(a.fileName.orEmpty(), color = K.colors.accentInk, style = MaterialTheme.typography.bodySmall)
                }
            }
        }
        DropdownMenu(menu, { menu = false }) {
            DropdownMenuItem(text = { Text(stringResource(R.string.common_edit)) }, onClick = { menu = false; editing = true })
            DropdownMenuItem(text = { Text(stringResource(R.string.common_delete), color = K.colors.danger) }, onClick = { menu = false; deleting = true })
        }
    }
    if (editing) TextFieldDialog(stringResource(R.string.common_edit), stringResource(R.string.common_content), c.content.orEmpty(), multiline = true, onDismiss = { editing = false }) {
        actions.run { app.api.editTaskComment(taskId, c.id.orEmpty(), UpdateTaskCommentRequest(content = it)); onChanged() }
    }
    if (deleting) ConfirmDialog(stringResource(R.string.task_comment_delete_confirm), onDismiss = { deleting = false }, onConfirm = {
        actions.run { app.api.deleteTaskComment(taskId, c.id.orEmpty()); onChanged() }
    })
}

@Composable
private fun CommentComposer(taskId: String, onSent: () -> Unit) {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    var text by rememberSaveable { mutableStateOf("") }
    val files = remember { mutableStateListOf<PickedFile>() }
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetMultipleContents()) { uris ->
        actions.run { uris.forEach { files += readPicked(ctx, it) } }
    }
    Surface(color = K.colors.surface, shadowElevation = 4.dp) {
        Column(Modifier.navigationBarsPadding().imePadding()) {
            if (files.isNotEmpty()) Row(Modifier.padding(horizontal = 12.dp, vertical = 4.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                files.forEach { f -> Pill(f.name, K.colors.blue) }
            }
            Row(Modifier.padding(8.dp), verticalAlignment = Alignment.CenterVertically) {
                IconButton(onClick = { picker.launch("*/*") }) { Icon(Solar.Paperclip, stringResource(R.string.task_attachments)) }
                OutlinedTextField(text, { text = it }, placeholder = { Text(stringResource(R.string.task_comment_hint)) }, maxLines = 5, modifier = Modifier.weight(1f))
                if (actions.busy) CircularProgressIndicator(Modifier.padding(12.dp).size(20.dp), strokeWidth = 2.dp)
                else IconButton(enabled = text.isNotBlank() || files.isNotEmpty(), onClick = {
                    actions.run {
                        val uploaded = files.map { app.upload(it, "task_comment_file", taskId) }
                        app.api.addTaskComment(
                            taskId,
                            CreateTaskCommentRequest(
                                content = text.trim(),
                                attachments = uploaded.map { CreateTaskCommentAttachment(it.contentType, it.fileName, it.fileUrl, it.sizeBytes) }.ifEmpty { null },
                            ),
                        )
                        text = ""; files.clear(); onSent()
                    }
                }) { Icon(Solar.Send, stringResource(R.string.common_send), tint = K.colors.accent) }
            }
        }
    }
}

@Composable
private fun AttachmentsTab(taskId: String) {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    val list = rememberQuery(taskId, topics = setOf(Topic.TASKS)) { app.api.listTaskAttachments(taskId) }
    var deleting by remember { mutableStateOf<String?>(null) }
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) actions.run {
            val f = app.upload(readPicked(ctx, uri), "task_file", taskId)
            app.api.addTaskAttachment(taskId, CreateTaskAttachmentRequest(f.contentType, f.fileName, f.fileUrl, f.sizeBytes))
            list.refresh()
        }
    }
    Column {
        val items = list.data
        if (items == null) LoadingBox()
        else {
            if (items.isEmpty()) EmptyState(stringResource(R.string.task_no_attachments))
            items.forEach { a ->
                ListRow(
                    a.fileName.orEmpty(),
                    subtitle = listOfNotNull(formatBytes(a.sizeBytes), a.uploaderName, fmtDate(a.createdAt)).joinToString(" · "),
                    leading = { Icon(Solar.File, null, tint = K.colors.accent) },
                    trailing = { IconButton(onClick = { deleting = a.id }) { Icon(Solar.Trash, stringResource(R.string.common_delete), tint = K.colors.inkFaint) } },
                    onClick = { openUrl(ctx, a.fileUrl) },
                )
            }
        }
        TextButton(onClick = { picker.launch("*/*") }, enabled = !actions.busy, modifier = Modifier.padding(horizontal = 8.dp)) {
            Icon(Solar.Paperclip, null); Spacer(Modifier.width(6.dp))
            Text(stringResource(if (actions.busy) R.string.common_uploading else R.string.common_upload))
        }
    }
    deleting?.let { id ->
        ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { deleting = null }, onConfirm = {
            actions.run { app.api.deleteTaskAttachment(taskId, id); list.refresh() }
        })
    }
}

@Composable
private fun HistoryTab(taskId: String) {
    val app = LocalApp.current
    val list = rememberQuery(taskId, topics = setOf(Topic.TASKS)) { app.api.listTaskUpdateHistory(taskId, limit = 100).items.orEmpty() }
    Column {
        val items = list.data
        if (items == null) LoadingBox()
        else if (items.isEmpty()) EmptyState(stringResource(R.string.task_no_history))
        else items.forEach { h ->
            ListRow(
                stringResource(R.string.common_changed_from_to, h.field.orEmpty(), h.oldValue?.ifBlank { null } ?: "—", h.newValue?.ifBlank { null } ?: "—"),
                subtitle = "${h.changedBy?.name.orEmpty()} · ${relativeTime(h.createdAt)}",
                titleMaxLines = 3,
                leading = { Avatar(h.changedBy?.name, url = h.changedBy?.avatar, size = 28.dp, profileId = h.changedBy?.id) },
            )
        }
    }
}

@Composable
private fun TaskFeedbackTab(taskId: String) {
    val app = LocalApp.current
    val list = rememberQuery(taskId, topics = setOf(Topic.FEEDBACK)) { app.api.listTaskFeedbacks(taskId) }
    Column {
        val items = list.data
        if (items == null) LoadingBox()
        else if (items.isEmpty()) EmptyState(stringResource(R.string.feedback_empty))
        else items.forEach { f ->
            ListRow(
                f.content.orEmpty(),
                subtitle = listOfNotNull(f.code, f.submitterName, fmtDate(f.createdAt)).joinToString(" · "),
                titleMaxLines = 3,
                trailing = { Pill(stringResource(feedbackStatusRes(f.status)), feedbackStatusHue(K.colors, f.status)) },
            )
        }
    }
}

