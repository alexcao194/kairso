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
    val actions = rememberActions()
    var title by remember { mutableStateOf("") }
    var description by remember { mutableStateOf("") }
    var status by remember { mutableStateOf(initialStatus) }
    var priority by remember { mutableStateOf<Int?>(null) }
    var moduleId by remember { mutableStateOf(initialModuleId) }
    var start by remember { mutableStateOf<LocalDate?>(null) }
    var due by remember { mutableStateOf<LocalDate?>(null) }
    var estimate by remember { mutableStateOf("") }
    var pick by remember { mutableStateOf<String?>(null) }

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = rememberBottomSheetState(SheetValue.Hidden, setOf(SheetValue.Hidden, SheetValue.Expanded))) {
        Column(Modifier.navigationBarsPadding().imePadding().padding(bottom = 16.dp)) {
            Text(
                stringResource(if (parentId != null) R.string.task_add_subtask else R.string.tasks_new),
                style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp),
            )
            OutlinedTextField(
                title, { title = it }, placeholder = { Text(stringResource(R.string.tasks_new_title_hint)) },
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp),
            )
            OutlinedTextField(
                description, { description = it }, label = { Text(stringResource(R.string.task_description)) }, minLines = 2,
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp),
            )
            Row(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(true, onClick = { pick = "status" }, label = { Text(stringResource(statusLabelRes(status))) }, leadingIcon = { StatusDot(status) })
                FilterChip(priority != null, onClick = { pick = "priority" }, label = { Text(stringResource(priorityLabelRes(priority))) })
                if (modules.isNotEmpty()) {
                    FilterChip(moduleId != null, onClick = { pick = "module" }, label = {
                        Text(modules.firstOrNull { it.id == moduleId }?.name ?: stringResource(R.string.task_module), maxLines = 1)
                    })
                }
            }
            DateField(stringResource(R.string.task_start), start, { start = it })
            DateField(stringResource(R.string.task_due), due, { due = it })
            PropertyRow(stringResource(R.string.task_estimate_hours)) {
                OutlinedTextField(estimate, { estimate = it.filter(Char::isDigit) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.width(120.dp))
            }
            PrimaryButton(
                stringResource(R.string.common_create),
                enabled = title.isNotBlank(),
                loading = actions.busy,
                modifier = Modifier.fillMaxWidth().padding(16.dp),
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
                        app.realtime.invalidate(Topic.TASKS)
                        onCreated(t)
                        onDismiss()
                    }
                },
            )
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
    }
}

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
