package com.kairso.app.feature.tasks

import com.kairso.app.ui.icons.Solar
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Icon
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import com.kairso.app.domain.statusColors
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.SheetValue
import androidx.compose.material3.rememberBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.api.generated.CreateTaskRequest
import com.kairso.app.data.api.generated.ModuleResponse
import com.kairso.app.data.api.generated.TaskResponse
import com.kairso.app.data.api.generated.TaskStatus
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.PRIORITY_LEVELS
import com.kairso.app.domain.TASK_STATUSES
import com.kairso.app.domain.friendlyDate
import com.kairso.app.domain.isDueToday
import com.kairso.app.domain.isOverdue
import com.kairso.app.domain.isoDate
import com.kairso.app.domain.priorityLabelRes
import com.kairso.app.domain.priorityLevel
import com.kairso.app.domain.priorityToApi
import com.kairso.app.domain.statusLabelRes
import com.kairso.app.ui.components.AvatarGroup
import com.kairso.app.ui.components.CountBadge
import com.kairso.app.ui.components.DateField
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.OptionsSheet
import com.kairso.app.ui.components.PrimaryButton
import com.kairso.app.ui.components.PriorityTag
import com.kairso.app.ui.components.PropertyRow
import com.kairso.app.ui.components.SheetOption
import com.kairso.app.ui.components.StatusChip
import com.kairso.app.ui.components.StatusDot
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.data.upload
import androidx.compose.foundation.verticalScroll
import com.kairso.app.ui.theme.K
import java.time.LocalDate

/** Status as a ring (open), ring with a dot (in progress / review), or a filled check (done). */
@Composable
fun StatusRing(status: TaskStatus?, size: Dp = 20.dp) {
    val c = statusColors(K.colors, status).dot
    when (status) {
        TaskStatus.Done, TaskStatus.Canceled -> Box(Modifier.size(size).clip(CircleShape).background(c), contentAlignment = Alignment.Center) {
            Icon(if (status == TaskStatus.Done) Icons.Default.Check else Icons.Default.Close, null, tint = Color.White, modifier = Modifier.size(size * 0.65f))
        }
        else -> Box(Modifier.size(size).border(2.dp, c, CircleShape), contentAlignment = Alignment.Center) {
            if (status == TaskStatus.InProgress || status == TaskStatus.Review) Box(Modifier.size(size * 0.4f).clip(CircleShape).background(c))
        }
    }
}

/** A task in a list: status ring, title, one quiet meta line (code, priority, place, due), assignees. */
@Composable
fun TaskRow(task: TaskResponse, modifier: Modifier = Modifier, projectName: String? = null, moduleName: String? = null, onClick: () -> Unit) {
    val overdue = task.isOverdue()
    Row(
        modifier.fillMaxWidth().clickable(onClick = onClick).heightIn(min = 64.dp).padding(horizontal = 16.dp, vertical = 12.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Box(Modifier.padding(top = 2.dp)) { StatusRing(task.status) }
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(task.title.orEmpty(), style = MaterialTheme.typography.bodyLarge.copy(fontWeight = FontWeight.Medium), maxLines = 2, overflow = TextOverflow.Ellipsis)
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                PriorityTag(priorityLevel(task.priority))
                Mono(task.code.orEmpty())
                val place = listOfNotNull(projectName, moduleName).joinToString(" · ")
                if (place.isNotEmpty()) Text(place, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
                if (task.endDate != null) {
                    val dueColor = when {
                        overdue -> MaterialTheme.colorScheme.error
                        task.isDueToday() -> K.colors.orange.ink
                        else -> MaterialTheme.colorScheme.onSurfaceVariant
                    }
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(Solar.CalendarSmall, null, tint = dueColor, modifier = Modifier.size(12.dp))
                        Spacer(Modifier.width(3.dp))
                        Text(friendlyDate(task.endDate), style = MaterialTheme.typography.bodySmall, color = dueColor, maxLines = 1)
                    }
                }
                if ((task.unreadCommentCount ?: 0) > 0) CountBadge(task.unreadCommentCount ?: 0, danger = true)
            }
        }
        val workers = task.workers.orEmpty().map { it.user?.name to it.user?.avatar }
        if (workers.isNotEmpty()) {
            Spacer(Modifier.width(8.dp))
            AvatarGroup(workers, 24.dp, max = 2)
        }
    }
}

@Composable
fun StatusPicker(current: TaskStatus?, onDismiss: () -> Unit, onPick: (TaskStatus) -> Unit) {
    OptionsSheet(
        stringResource(R.string.task_status),
        TASK_STATUSES.map { s -> SheetOption(s, stringResource(statusLabelRes(s)), leading = { StatusChip(s) }) },
        selected = current, onDismiss = onDismiss, onSelect = onPick,
    )
}

/** Picks a UI priority level 0..3 or none (-1). */
@Composable
fun PriorityPicker(current: Int?, onDismiss: () -> Unit, onPick: (Int?) -> Unit) {
    OptionsSheet(
        stringResource(R.string.task_priority),
        PRIORITY_LEVELS.map { l -> SheetOption(l, stringResource(priorityLabelRes(l)), leading = { PriorityTag(l) }) } +
            SheetOption(-1, stringResource(R.string.priority_none)),
        selected = current ?: -1, onDismiss = onDismiss, onSelect = { onPick(if (it < 0) null else it) },
    )
}

/**
 * Bottom sheet to create a task in [projectId]; [parentId] makes it a subtask.
 * [modules] lets the user put it in a module.
 */
@Composable
fun CreateTaskSheet(
    workspaceId: String,
    projectId: String,
    onDismiss: () -> Unit,
    parentId: String? = null,
    modules: List<ModuleResponse> = emptyList(),
    initialStatus: TaskStatus = TaskStatus.Todo,
    initialModuleId: String? = null,
    onCreated: (TaskResponse) -> Unit = {},
) {
    val app = LocalApp.current
    val ctx = androidx.compose.ui.platform.LocalContext.current
    val actions = rememberActions()
    var title by remember { mutableStateOf("") }
    var description by remember { mutableStateOf("") }
    var status by remember { mutableStateOf(initialStatus) }
    var priority by remember { mutableStateOf<Int?>(2) }
    var moduleId by remember { mutableStateOf(initialModuleId) }
    var start by remember { mutableStateOf<LocalDate?>(null) }
    var due by remember { mutableStateOf<LocalDate?>(null) }
    var estimate by remember { mutableStateOf("") }
    var pick by remember { mutableStateOf<String?>(null) }
    // Same fields as the web dialog: people, fault holders, labels and files are applied right after the task exists.
    val workers = remember { androidx.compose.runtime.mutableStateListOf<Pair<String, String>>() }
    val faults = remember { androidx.compose.runtime.mutableStateListOf<Pair<String, String>>() }
    var labelIds by remember { mutableStateOf(emptySet<String>()) }
    val files = remember { androidx.compose.runtime.mutableStateListOf<android.net.Uri>() }
    val labels = rememberQuery(projectId, topics = setOf(Topic.LABELS)) { app.api.listTaskLabels(workspaceId, projectId, limit = 200).items.orEmpty() }
    val filePicker = androidx.activity.compose.rememberLauncherForActivityResult(androidx.activity.result.contract.ActivityResultContracts.GetMultipleContents()) { files += it }
    val datesInvalid = start != null && due != null && due!!.isBefore(start)

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = rememberBottomSheetState(SheetValue.Hidden, setOf(SheetValue.Hidden, SheetValue.Expanded))) {
        Column(Modifier.navigationBarsPadding().imePadding().verticalScroll(androidx.compose.foundation.rememberScrollState()).padding(bottom = 16.dp)) {
            Text(
                stringResource(if (parentId != null) R.string.task_add_subtask else R.string.tasks_new),
                style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp),
            )
            OutlinedTextField(
                title, { title = it }, label = { Text(stringResource(R.string.common_title) + " *") },
                placeholder = { Text(stringResource(R.string.tasks_new_title_hint)) }, singleLine = true,
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp),
            )
            OutlinedTextField(
                description, { description = it }, label = { Text(stringResource(R.string.task_description)) }, minLines = 2,
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp),
            )
            // Labelled rows, each showing its value in its own colors (status pill, priority tag).
            PropertyRow(stringResource(R.string.common_status), onClick = { pick = "status" }) { StatusChip(status) }
            PropertyRow(stringResource(R.string.task_priority), onClick = { pick = "priority" }) {
                if (priority == null) Text(stringResource(R.string.priority_none), color = K.colors.inkFaint) else PriorityTag(priority, showLabel = true)
            }
            if (modules.isNotEmpty()) {
                PropertyRow(stringResource(R.string.task_module), onClick = { pick = "module" }) {
                    Text(modules.firstOrNull { it.id == moduleId }?.name ?: stringResource(R.string.tasks_no_module), color = if (moduleId == null) K.colors.inkFaint else K.colors.ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
            PropertyRow(stringResource(R.string.task_workers), onClick = { pick = "workers" }) {
                Text(workers.joinToString { it.second }.ifEmpty { stringResource(R.string.task_unassigned) }, color = if (workers.isEmpty()) K.colors.inkFaint else K.colors.ink, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            PropertyRow(stringResource(R.string.task_fault_holders), onClick = { pick = "faults" }) {
                Text(faults.joinToString { it.second }.ifEmpty { stringResource(R.string.common_not_set) }, color = if (faults.isEmpty()) K.colors.inkFaint else K.colors.ink, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            PropertyRow(stringResource(R.string.task_labels), onClick = { pick = "labels" }) {
                val chosen = labels.data.orEmpty().filter { it.id in labelIds }
                if (chosen.isEmpty()) Text(stringResource(R.string.common_not_set), color = K.colors.inkFaint)
                else Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) { chosen.take(3).forEach { com.kairso.app.ui.components.LabelChip(it.name, it.color) } }
            }
            DateField(stringResource(R.string.task_start), start, { start = it })
            DateField(stringResource(R.string.task_due), due, { due = it })
            if (datesInvalid) Text(stringResource(R.string.task_due_before_start), color = K.colors.danger, style = MaterialTheme.typography.bodySmall, modifier = Modifier.padding(horizontal = 16.dp))
            PropertyRow(stringResource(R.string.task_estimate_hours)) {
                OutlinedTextField(estimate, { estimate = it.filter(Char::isDigit) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.width(120.dp))
            }
            PropertyRow(stringResource(R.string.task_attachments), onClick = { filePicker.launch("*/*") }) {
                Text(if (files.isEmpty()) stringResource(R.string.task_add_files) else pluralCount(files.size), color = if (files.isEmpty()) K.colors.accent else K.colors.ink)
            }
            files.forEachIndexed { i, u ->
                Row(Modifier.padding(horizontal = 16.dp, vertical = 2.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(u.lastPathSegment.orEmpty().substringAfterLast('/'), style = MaterialTheme.typography.bodySmall, modifier = Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Icon(Icons.Default.Close, stringResource(R.string.common_delete), Modifier.size(20.dp).clickable { files.removeAt(i) }, tint = K.colors.inkFaint)
                }
            }
            Row(Modifier.fillMaxWidth().padding(16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                com.kairso.app.ui.components.SecondaryButton(stringResource(R.string.common_cancel), onClick = onDismiss, modifier = Modifier.weight(1f))
                PrimaryButton(
                    stringResource(R.string.common_create),
                    enabled = title.isNotBlank() && !datesInvalid,
                    loading = actions.busy,
                    modifier = Modifier.weight(1f),
                    onClick = {
                        actions.run {
                            val t = app.api.createTask(
                                workspaceId, projectId,
                                CreateTaskRequest(
                                    title = title.trim(),
                                    description = description.trim().ifEmpty { null },
                                    status = status,
                                    priority = priority?.let { priorityToApi(it) },
                                    moduleId = moduleId,
                                    parentId = parentId,
                                    startDate = start?.let { isoDate(it) },
                                    endDate = due?.let { isoDate(it) },
                                    estimation = estimate.toIntOrNull(),
                                ),
                            )
                            val id = t.id.orEmpty()
                            workers.forEach { app.api.assignWorkerToTask(id, it.first, com.kairso.app.data.api.generated.AssignTaskWorkerRequest()) }
                            faults.forEach { app.api.assignFaultHolderToTask(id, it.first, com.kairso.app.data.api.generated.AssignTaskFaultHolderRequest()) }
                            labelIds.forEach { app.api.attachLabelToTask(id, it) }
                            files.forEach { u ->
                                val f = app.upload(com.kairso.app.data.readPicked(ctx, u), "task_file", id)
                                app.api.addTaskAttachment(id, com.kairso.app.data.api.generated.CreateTaskAttachmentRequest(f.contentType, f.fileName, f.fileUrl, f.sizeBytes))
                            }
                            app.realtime.invalidate(Topic.TASKS)
                            onCreated(t)
                            onDismiss()
                        }
                    },
                )
            }
        }
    }
    when (pick) {
        "status" -> StatusPicker(status, { pick = null }) { status = it }
        "priority" -> PriorityPicker(priority, { pick = null }) { priority = it }
        "module" -> OptionsSheet(
            stringResource(R.string.task_module),
            listOf(SheetOption<String?>(null, stringResource(R.string.tasks_no_module))) + modules.map { SheetOption<String?>(it.id, it.name.orEmpty()) },
            selected = moduleId, onDismiss = { pick = null }, onSelect = { moduleId = it },
        )
        "workers", "faults" -> {
            val list = if (pick == "workers") workers else faults
            com.kairso.app.ui.components.MemberPickerSheet(
                stringResource(if (pick == "workers") R.string.task_add_worker else R.string.task_add_fault_holder),
                excludeIds = list.map { it.first }.toSet(), onDismiss = { pick = null },
            ) { uid, name -> list += uid to name }
        }
        "labels" -> com.kairso.app.ui.components.MultiSelectSheet(
            stringResource(R.string.task_labels),
            labels.data.orEmpty().map { SheetOption(it.id.orEmpty(), it.name.orEmpty(), leading = { com.kairso.app.ui.components.LabelChip(it.name, it.color) }) },
            initial = labelIds, onDismiss = { pick = null },
        ) { labelIds = it }
    }
}

@Composable
private fun pluralCount(n: Int) = androidx.compose.ui.res.pluralStringResource(R.plurals.files_count, n, n)

/** Quiet header above a group of rows: optional leading mark, title, count, trailing note. */
@Composable
fun GroupHeader(title: String, count: Int, extra: String? = null, leading: (@Composable () -> Unit)? = null) {
    Row(
        Modifier.fillMaxWidth().padding(start = 20.dp, end = 20.dp, top = 18.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        leading?.invoke()
        Text(title, style = MaterialTheme.typography.titleMedium)
        Text(count.toString(), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.weight(1f))
        if (extra != null) Mono(extra)
    }
}
