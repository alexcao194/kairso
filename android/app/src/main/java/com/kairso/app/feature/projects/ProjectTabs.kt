package com.kairso.app.feature.projects

import androidx.compose.foundation.layout.WindowInsets
import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.components.KFab
import androidx.compose.ui.res.pluralStringResource
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SegmentedButton
import com.kairso.app.ui.components.GanttZoom
import com.kairso.app.ui.components.GanttRow
import com.kairso.app.ui.components.GanttBar
import com.kairso.app.ui.components.Gantt
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.allModules
import com.kairso.app.data.allProjects
import com.kairso.app.data.api.generated.CreateModuleAttachmentRequest
import com.kairso.app.data.api.generated.CreateModuleRequest
import com.kairso.app.data.api.generated.CreateModuleSprintRequest
import com.kairso.app.data.api.generated.CreateProjectFeedbackRequest
import com.kairso.app.data.api.generated.FeedbackStatus
import com.kairso.app.data.api.generated.FeedbackType
import com.kairso.app.data.api.generated.ModuleResponse
import com.kairso.app.data.api.generated.ModuleStatus
import com.kairso.app.data.api.generated.ProjectFeedbackResponse
import com.kairso.app.data.api.generated.SprintStatus
import com.kairso.app.data.api.generated.TaskStatus
import com.kairso.app.data.api.generated.UpdateFeedbackResponseRequest
import com.kairso.app.data.api.generated.UpdateFeedbackStatusRequest
import com.kairso.app.data.api.generated.UpdateModuleRequest
import com.kairso.app.data.api.generated.UpdateModuleSprintRequest
import com.kairso.app.data.readPicked
import com.kairso.app.data.realtime.Topic
import com.kairso.app.data.upload
import com.kairso.app.domain.TASK_STATUSES
import com.kairso.app.domain.feedbackStatusHue
import com.kairso.app.domain.feedbackStatusRes
import com.kairso.app.domain.feedbackTypeRes
import com.kairso.app.domain.priorityLabelRes
import com.kairso.app.domain.priorityToApi
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.fmtDayMonth
import com.kairso.app.domain.fmtHours
import com.kairso.app.domain.fmtNumber
import com.kairso.app.domain.formatBytes
import com.kairso.app.domain.isoDate
import com.kairso.app.domain.monthKey
import com.kairso.app.domain.PRIORITY_LEVELS
import com.kairso.app.domain.priorityHue
import kotlinx.coroutines.async
import com.kairso.app.ui.components.LoadingBox
import androidx.compose.foundation.layout.fillMaxHeight
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import com.kairso.app.domain.moduleStatusHue
import com.kairso.app.domain.moduleStatusRes
import com.kairso.app.domain.parseDate
import com.kairso.app.domain.priorityLevel
import com.kairso.app.domain.sprintStatusRes
import com.kairso.app.domain.statusColors
import com.kairso.app.domain.statusLabelRes
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.ChipRow
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.DateField
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.FormDialog
import com.kairso.app.ui.components.FormField
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Metric
import com.kairso.app.ui.components.MetricStrip
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.OptionsSheet
import com.kairso.app.ui.components.Page
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PriorityTag
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.SheetOption
import com.kairso.app.ui.components.StatusDot
import com.kairso.app.ui.components.loadMoreItem
import com.kairso.app.ui.components.openUrl
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberPaged
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.theme.K
import androidx.compose.material.icons.filled.CheckCircle
import java.time.LocalDate

// ---- Modules ------------------------------------------------------------------------

@Composable
fun ModulesTab(projectId: String) {
    val app = LocalApp.current
    val actions = rememberActions()
    val modules = rememberQuery(projectId, topics = setOf(Topic.MODULES)) { app.api.allModules(projectId) }
    var creating by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf<ModuleResponse?>(null) }
    val expanded = remember { mutableStateMapOf<String, Boolean>() }
    var view by rememberSaveable { mutableStateOf("list") }
    Scaffold(
        contentWindowInsets = WindowInsets(0),
        floatingActionButton = { KFab(stringResource(R.string.modules_new)) { creating = true } },
        containerColor = K.colors.bg,
    ) { pad ->
        QueryContent(modules, Modifier.padding(pad)) { list ->
          Column {
            SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp)) {
                listOf("list" to R.string.view_list, "timeline" to R.string.view_timeline).forEachIndexed { i, (k, l) ->
                    SegmentedButton(view == k, onClick = { view = k }, shape = SegmentedButtonDefaults.itemShape(i, 2)) { Text(stringResource(l)) }
                }
            }
            if (view == "timeline") {
                ModulesTimeline(list) { editing = it }
                return@Column
            }
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 96.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (list.isEmpty()) item { EmptyState(stringResource(R.string.modules_empty)) }
                items(list, key = { it.id.orEmpty() }) { m ->
                    val open = expanded[m.id] == true
                    KCard {
                        Column(Modifier.clickable { expanded[m.id.orEmpty()] = !open }.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(m.name.orEmpty(), style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
                                Pill(stringResource(moduleStatusRes(m.status)), moduleStatusHue(K.colors, m.status), dot = true)
                                IconButton(onClick = { editing = m }) { Icon(Solar.Pen, stringResource(R.string.common_edit), tint = K.colors.inkFaint) }
                            }
                            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                Mono("${fmtDate(m.startDate)} → ${fmtDate(m.endDate)}")
                                Mono(pluralStringResource(R.plurals.count_tasks, m.taskCount ?: 0, m.taskCount ?: 0) + " · " + stringResource(R.string.common_hours_short, fmtHours(m.totalEstimation)))
                            }
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(stringResource(R.string.module_sprints) + " (${m.sprints.orEmpty().size})", style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint, modifier = Modifier.weight(1f))
                                Icon(if (open) Solar.AltArrowUp else Solar.AltArrowDown, null, tint = K.colors.inkFaint)
                            }
                        }
                        if (open) ModuleDetails(m) { modules.refresh() }
                    }
                }
            }
          }
        }
    }
    if (creating) ModuleDialog(null, onDismiss = { creating = false }) { name, start, end, _ ->
        actions.run {
            app.api.createModule(projectId, CreateModuleRequest(name = name, startDate = start?.let(::isoDate), endDate = end?.let(::isoDate)))
            modules.refresh()
        }
    }
    editing?.let { m ->
        ModuleDialog(m, onDismiss = { editing = null }, onDelete = {
            actions.run { app.api.deleteModule(m.id.orEmpty()); modules.refresh() }
        }) { name, start, end, status ->
            actions.run {
                app.api.updateModule(m.id.orEmpty(), UpdateModuleRequest(name = name, startDate = start?.let(::isoDate), endDate = end?.let(::isoDate), status = status))
                modules.refresh()
            }
        }
    }
}

/** Modules on a Gantt: one bar per sprint (or the module's dates) plus its release day. */
@Composable
private fun ModulesTimeline(modules: List<ModuleResponse>, onOpen: (ModuleResponse) -> Unit) {
    val k = K.colors
    val rows = modules.mapNotNull { m ->
        val bars = mutableListOf<GanttBar>()
        val sprints = m.sprints.orEmpty().mapNotNull { sp ->
            val s = parseDate(sp.startDate) ?: return@mapNotNull null
            val e = parseDate(sp.endDate) ?: s
            val color = when (sp.status) { SprintStatus.Active -> k.amber.vivid; SprintStatus.Completed -> k.green.vivid; else -> k.blue.vivid }
            GanttBar(s, maxOf(s, e), color, sp.name.orEmpty())
        }
        if (sprints.isNotEmpty()) bars += sprints
        else parseDate(m.startDate)?.let { s -> bars += GanttBar(s, maxOf(s, parseDate(m.endDate) ?: s), moduleStatusHue(k, m.status).vivid) }
        val release = if (m.status == ModuleStatus.Released) parseDate(m.releasedAt) ?: parseDate(m.endDate) else parseDate(m.endDate)
        if (release != null) bars += GanttBar(release, release, k.violet.vivid)
        if (bars.isEmpty()) null else GanttRow(m.id.orEmpty(), m.name.orEmpty(), bars = bars) { onOpen(m) }
    }
    Gantt(rows, defaultZoom = GanttZoom.Month) { EmptyState(stringResource(R.string.timeline_none_modules)) }
}

@Composable
private fun ModuleDialog(
    m: ModuleResponse?,
    onDismiss: () -> Unit,
    onDelete: (() -> Unit)? = null,
    onSave: (String, LocalDate?, LocalDate?, ModuleStatus?) -> Unit,
) {
    var start by remember { mutableStateOf(parseDate(m?.startDate)) }
    var end by remember { mutableStateOf(parseDate(m?.endDate)) }
    var status by remember { mutableStateOf(m?.status) }
    var pickStatus by remember { mutableStateOf(false) }
    var confirmDelete by remember { mutableStateOf(false) }
    FormDialog(
        title = stringResource(if (m == null) R.string.modules_new else R.string.common_edit),
        fields = listOf(FormField("name", stringResource(R.string.common_name), m?.name.orEmpty(), required = true)),
        onDismiss = onDismiss,
        extra = {
            DateField(stringResource(R.string.common_start), start, { start = it })
            DateField(stringResource(R.string.common_end), end, { end = it })
            if (m != null) {
                ListRow(stringResource(R.string.common_status), trailing = { Pill(stringResource(moduleStatusRes(status)), moduleStatusHue(K.colors, status)) }, onClick = { pickStatus = true })
                if (onDelete != null) TextButton(onClick = { confirmDelete = true }) { Text(stringResource(R.string.common_delete), color = K.colors.danger) }
            }
        },
    ) { onSave(it.getValue("name"), start, end, status) }
    if (pickStatus) OptionsSheet(
        stringResource(R.string.common_status),
        ModuleStatus.entries.map { SheetOption(it, stringResource(moduleStatusRes(it))) },
        selected = status, onDismiss = { pickStatus = false }, onSelect = { status = it },
    )
    if (confirmDelete && onDelete != null) ConfirmDialog(stringResource(R.string.module_delete_confirm), onDismiss = { confirmDelete = false }, onConfirm = { onDelete(); onDismiss() })
}

@Composable
private fun ModuleDetails(m: ModuleResponse, refresh: () -> Unit) {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    val attachments = rememberQuery(m.id, topics = setOf(Topic.MODULES)) { app.api.listModuleAttachments(m.id.orEmpty()) }
    var newSprint by remember { mutableStateOf(false) }
    var sprintStatus by remember { mutableStateOf<String?>(null) }
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) actions.run {
            val f = app.upload(readPicked(ctx, uri), "module_file", m.id)
            app.api.addModuleAttachment(m.id.orEmpty(), CreateModuleAttachmentRequest(f.contentType, f.fileName, f.fileUrl, f.sizeBytes))
            attachments.refresh(); refresh()
        }
    }
    Column {
        KDivider()
        m.sprints.orEmpty().forEach { s ->
            ListRow(
                s.name.orEmpty(),
                subtitle = listOfNotNull("${fmtDayMonth(s.startDate)} → ${fmtDayMonth(s.endDate)}", s.goal).joinToString(" · "),
                trailing = { Pill(stringResource(sprintStatusRes(s.status)), if (s.status == SprintStatus.Active) K.colors.amber else if (s.status == SprintStatus.Completed) K.colors.green else K.colors.blue) },
                onClick = { sprintStatus = s.id },
            )
        }
        TextButton(onClick = { newSprint = true }, modifier = Modifier.padding(horizontal = 8.dp)) {
            Icon(Solar.Add, null); Spacer(Modifier.width(4.dp)); Text(stringResource(R.string.module_new_sprint))
        }
        KDivider()
        Text(stringResource(R.string.module_attachments), style = MaterialTheme.typography.labelMedium, color = K.colors.inkFaint, modifier = Modifier.padding(start = 16.dp, top = 10.dp))
        attachments.data.orEmpty().forEach { a ->
            ListRow(
                a.fileName.orEmpty(), subtitle = formatBytes(a.sizeBytes),
                leading = { Icon(Solar.File, null, tint = K.colors.accent) },
                trailing = {
                    IconButton(onClick = { actions.run { app.api.deleteModuleAttachment(m.id.orEmpty(), a.id.orEmpty()); attachments.refresh() } }) {
                        Icon(Solar.Trash, stringResource(R.string.common_delete), tint = K.colors.inkFaint)
                    }
                },
                onClick = { openUrl(ctx, a.fileUrl) },
            )
        }
        TextButton(onClick = { picker.launch("*/*") }, enabled = !actions.busy, modifier = Modifier.padding(horizontal = 8.dp)) {
            Icon(Solar.Paperclip, null); Spacer(Modifier.width(4.dp)); Text(stringResource(if (actions.busy) R.string.common_uploading else R.string.common_upload))
        }
    }
    if (newSprint) {
        var start by remember { mutableStateOf<LocalDate?>(LocalDate.now()) }
        var end by remember { mutableStateOf<LocalDate?>(LocalDate.now().plusDays(13)) }
        FormDialog(
            stringResource(R.string.module_new_sprint),
            listOf(FormField("name", stringResource(R.string.common_name), required = true), FormField("goal", stringResource(R.string.module_sprint_goal), multiline = true)),
            onDismiss = { newSprint = false },
            extra = {
                DateField(stringResource(R.string.common_start), start, { start = it }, clearable = false)
                DateField(stringResource(R.string.common_end), end, { end = it }, clearable = false)
            },
        ) { v ->
            actions.run {
                app.api.createSprint(m.id.orEmpty(), CreateModuleSprintRequest(name = v["name"], goal = v["goal"]?.ifBlank { null }, startDate = start?.toString(), endDate = end?.toString()))
                refresh()
            }
        }
    }
    sprintStatus?.let { sid ->
        val s = m.sprints.orEmpty().firstOrNull { it.id == sid }
        OptionsSheet(
            s?.name.orEmpty(),
            SprintStatus.entries.map { SheetOption<SprintStatus?>(it, stringResource(sprintStatusRes(it))) } + SheetOption<SprintStatus?>(null, stringResource(R.string.common_delete)),
            selected = s?.status,
            onDismiss = { sprintStatus = null },
        ) { st ->
            actions.run {
                if (st == null) app.api.deleteSprint(m.id.orEmpty(), sid) else app.api.updateSprint(m.id.orEmpty(), sid, UpdateModuleSprintRequest(status = st))
                refresh()
            }
        }
    }
}

// ---- Feedback --------------------------------------------------------------------------

@Composable
fun FeedbackTab(projectId: String) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    var status by rememberSaveable { mutableStateOf<String?>(null) }
    var open by remember { mutableStateOf<ProjectFeedbackResponse?>(null) }
    var creating by remember { mutableStateOf(false) }
    val list = rememberPaged(projectId, status, topics = setOf(Topic.FEEDBACK)) { page ->
        app.api.listProjectFeedbacks(ws.id, projectId, status = status, limit = 30, page = page).let { Page(it.items.orEmpty(), it.hasMore == true) }
    }
    Scaffold(
        contentWindowInsets = WindowInsets(0),
        floatingActionButton = { KFab(stringResource(R.string.feedback_new)) { creating = true } },
        containerColor = K.colors.bg,
    ) { pad ->
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp)) {
            item {
                ChipRow(listOf<String?>(null) + FeedbackStatus.entries.map { it.value }, status, label = {
                    if (it == null) stringResource(R.string.common_all) else stringResource(feedbackStatusRes(FeedbackStatus(it)))
                }, onSelect = { status = it })
            }
            if (list.items.isEmpty() && !list.loading) item { EmptyState(stringResource(R.string.feedback_empty)) }
            items(list.items, key = { it.id.orEmpty() }) { f ->
                Column(Modifier.fillMaxWidth().clickable { open = f }.background(K.colors.surface).padding(horizontal = 16.dp, vertical = 12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Mono(f.code.orEmpty())
                        Pill(stringResource(feedbackTypeRes(f.feedbackType)), if (f.feedbackType == FeedbackType.Bug) K.colors.rose else K.colors.blue)
                        PriorityTag(priorityLevel(f.priority))
                        Spacer(Modifier.weight(1f))
                        Pill(stringResource(feedbackStatusRes(f.status)), feedbackStatusHue(K.colors, f.status), dot = true)
                    }
                    Text(f.content.orEmpty(), style = MaterialTheme.typography.bodyLarge, maxLines = 3)
                    Text(listOfNotNull(f.featureName, f.submitterName, f.submitterCompany, fmtDate(f.createdAt)).joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint)
                }
                KDivider()
            }
            loadMoreItem(list)
        }
    }
    open?.let { f -> FeedbackSheet(f, onDismiss = { open = null }) { list.refresh() } }
    if (creating) CreateFeedbackDialog(projectId, onDismiss = { creating = false }) { list.refresh() }
}

/** Same fields as the web form; the server requires feature, content, submitter, company and priority. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun CreateFeedbackDialog(projectId: String, onDismiss: () -> Unit, onCreated: () -> Unit) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    var type by remember { mutableStateOf(FeedbackType.Feature) }
    var priority by remember { mutableStateOf(2) }
    val images = remember { androidx.compose.runtime.mutableStateListOf<String>() }
    var uploading by remember { mutableStateOf(false) }
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) {
            uploading = true
            actions.run(onError = { uploading = false }) {
                images += app.upload(readPicked(ctx, uri), "project", projectId).fileUrl
                uploading = false
            }
        }
    }
    FormDialog(
        stringResource(R.string.feedback_new),
        listOf(
            FormField("feature", stringResource(R.string.feedback_feature_name), required = true),
            FormField("content", stringResource(R.string.common_content), multiline = true, required = true),
            FormField("name", stringResource(R.string.feedback_submitter), initial = ws.me?.name.orEmpty(), required = true),
            FormField("company", stringResource(R.string.feedback_company), required = true),
        ),
        onDismiss = onDismiss,
        canConfirm = !uploading,
        extra = {
            Text(stringResource(R.string.feedback_type), style = MaterialTheme.typography.labelLarge)
            androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                listOf(FeedbackType.Feature, FeedbackType.Improvement, FeedbackType.Bug).forEach { t ->
                    androidx.compose.material3.FilterChip(selected = type == t, onClick = { type = t }, label = { Text(stringResource(feedbackTypeRes(t))) })
                }
            }
            Text(stringResource(R.string.task_priority) + " *", style = MaterialTheme.typography.labelLarge)
            androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                listOf(0, 1, 2, 3).forEach { l ->
                    androidx.compose.material3.FilterChip(selected = priority == l, onClick = { priority = l }, label = { Text(stringResource(priorityLabelRes(l))) })
                }
            }
            Text(stringResource(R.string.feedback_images), style = MaterialTheme.typography.labelLarge)
            androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                images.forEachIndexed { i, u ->
                    Box {
                        coil3.compose.AsyncImage(model = u, contentDescription = null, contentScale = androidx.compose.ui.layout.ContentScale.Crop, modifier = Modifier.size(48.dp).clip(RoundedCornerShape(6.dp)))
                        Icon(Solar.Close, stringResource(R.string.common_delete), tint = K.colors.danger, modifier = Modifier.align(Alignment.TopEnd).size(18.dp).clickable { images.removeAt(i) })
                    }
                }
                TextButton(onClick = { picker.launch("image/*") }, enabled = !uploading) { Text(stringResource(if (uploading) R.string.feedback_uploading else R.string.feedback_attach_image)) }
            }
        },
    ) { v ->
        actions.run {
            app.api.createProjectFeedback(
                ws.id, projectId,
                CreateProjectFeedbackRequest(
                    content = v["content"], featureName = v["feature"], submitterName = v["name"], submitterCompany = v["company"],
                    feedbackType = type.value, priority = priorityToApi(priority), images = images.toList().ifEmpty { null },
                ),
            )
            onCreated()
        }
    }
}

@Composable
private fun FeedbackSheet(f: ProjectFeedbackResponse, onDismiss: () -> Unit, onChanged: () -> Unit) {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    var pickStatus by remember { mutableStateOf(false) }
    var responding by remember { mutableStateOf(false) }
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.verticalScroll(rememberScrollState()).navigationBarsPadding().padding(bottom = 16.dp)) {
            Row(Modifier.padding(horizontal = 16.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Mono(f.code.orEmpty())
                Pill(stringResource(feedbackTypeRes(f.feedbackType)), K.colors.blue)
            }
            Text(f.content.orEmpty(), style = MaterialTheme.typography.bodyLarge, modifier = Modifier.padding(16.dp))
            f.images.orEmpty().forEach { url ->
                TextButton(onClick = { openUrl(ctx, url) }, modifier = Modifier.padding(horizontal = 8.dp)) { Text(url.substringAfterLast('/'), maxLines = 1) }
            }
            KDivider()
            ListRow(stringResource(R.string.common_status), trailing = { Pill(stringResource(feedbackStatusRes(f.status)), feedbackStatusHue(K.colors, f.status), dot = true) }, onClick = { pickStatus = true })
            ListRow(stringResource(R.string.feedback_submitter), subtitle = listOfNotNull(f.submitterName, f.submitterCompany).joinToString(" · ").ifEmpty { "—" })
            ListRow(stringResource(R.string.feedback_feature_name), subtitle = f.featureName ?: "—")
            ListRow(
                stringResource(R.string.feedback_response),
                subtitle = f.response ?: stringResource(R.string.feedback_response_hint),
                trailing = { Icon(Solar.Pen, null, tint = K.colors.inkFaint) },
                onClick = { responding = true },
            )
            if (f.expectedFixDate != null) ListRow(stringResource(R.string.feedback_expected_fix), subtitle = fmtDate(f.expectedFixDate))
            if (f.tasks.orEmpty().isNotEmpty()) {
                SectionHeader(stringResource(R.string.feedback_linked_tasks))
                f.tasks.orEmpty().forEach { t -> ListRow(t.code.orEmpty(), trailing = { Text(stringResource(statusLabelRes(t.status?.let { TaskStatus(it) }))) }) }
            }
        }
    }
    if (pickStatus) OptionsSheet(
        stringResource(R.string.common_status),
        FeedbackStatus.entries.map { SheetOption(it, stringResource(feedbackStatusRes(it))) },
        selected = f.status, onDismiss = { pickStatus = false },
    ) { s -> actions.run { app.api.setProjectFeedbackStatus(f.id.orEmpty(), UpdateFeedbackStatusRequest(status = s)); onChanged(); onDismiss() } }
    if (responding) {
        var fix by remember { mutableStateOf(parseDate(f.expectedFixDate)) }
        FormDialog(
            stringResource(R.string.feedback_response),
            listOf(FormField("r", stringResource(R.string.feedback_response), f.response.orEmpty(), multiline = true, hint = stringResource(R.string.feedback_response_hint))),
            onDismiss = { responding = false },
            extra = { DateField(stringResource(R.string.feedback_expected_fix), fix, { fix = it }) },
        ) { v ->
            actions.run {
                app.api.setProjectFeedbackResponse(f.id.orEmpty(), UpdateFeedbackResponseRequest(response = v["r"], expectedFixDate = fix?.let(::isoDate)))
                onChanged(); onDismiss()
            }
        }
    }
}

// ---- Stats ----------------------------------------------------------------------------

@Composable
fun StatsTab(projectId: String) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    var period by rememberSaveable { mutableStateOf("month") }
    val stats = rememberQuery(projectId, period, topics = setOf(Topic.TASKS)) {
        app.api.getTaskStatistics(ws.id, projectId = projectId, month = if (period == "month") monthKey(LocalDate.now()) else null)
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 32.dp)) {
        item {
            ChipRow(listOf("month", "all"), period, label = { stringResource(if (it == "month") R.string.stats_period_month else R.string.stats_period_all) }, onSelect = { period = it })
        }
        item {
            QueryContent(stats) { s ->
                val t = s.totals
                Column {
                    MetricStrip(
                        listOf(
                            Metric(stringResource(R.string.stats_total_tasks), fmtNumber(t?.totalTasks), K.colors.blue, Solar.Chart),
                            Metric(stringResource(R.string.stats_done), fmtNumber(t?.done), K.colors.green, Solar.CheckCircle),
                            Metric(stringResource(R.string.stats_overdue), fmtNumber(t?.totalOverdue), K.colors.rose, Solar.Danger),
                            Metric(stringResource(R.string.stats_late), fmtHours(t?.totalLate), K.colors.orange, Solar.Clock),
                            Metric(stringResource(R.string.stats_bugs), fmtHours(t?.totalBug), K.colors.pink, Solar.Bug),
                            Metric(stringResource(R.string.stats_cycle), stringResource(R.string.stats_cycle_days, fmtNumber(t?.avgCycleDays)), K.colors.violet, Solar.Clock),
                        ),
                    )
                    SectionHeader(stringResource(R.string.stats_by_status))
                    val counts = listOf(t?.backlog, t?.todo, t?.inProgress, t?.review, t?.done, t?.canceled).map { it ?: 0 }
                    KCard(Modifier.padding(horizontal = 16.dp)) {
                        StatusBar(counts)
                        TASK_STATUSES.forEachIndexed { i, st ->
                            Row(Modifier.padding(horizontal = 14.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                                StatusDot(st)
                                Spacer(Modifier.width(8.dp))
                                Text(stringResource(statusLabelRes(st)), modifier = Modifier.weight(1f))
                                Mono(counts[i].toString(), color = K.colors.ink)
                            }
                        }
                        Spacer(Modifier.height(8.dp))
                    }
                    TaskStatsSections(projectId, t, s.members.orEmpty())
                    SectionHeader(stringResource(R.string.stats_by_member))
                    KCard(Modifier.padding(horizontal = 16.dp)) {
                        val members = s.members.orEmpty().sortedByDescending { it.totalTasks ?: 0 }
                        if (members.isEmpty()) EmptyState(stringResource(R.string.analytics_no_data))
                        members.forEachIndexed { i, m ->
                            if (i > 0) KDivider()
                            ListRow(
                                m.memberName.orEmpty(),
                                subtitle = "${stringResource(R.string.stats_done)} ${m.done ?: 0}/${m.totalTasks ?: 0} · ${stringResource(R.string.stats_overdue)} ${m.totalOverdue ?: 0} · ${stringResource(R.string.stats_estimate)} ${fmtHours(m.totalEstimation)}",
                                leading = { Avatar(m.memberName, url = m.memberAvatar, size = 32.dp, profileId = m.memberId) },
                            )
                        }
                    }
                }
            }
        }
    }
}

/**
 * Same sections as the web stats page: priority, estimated hours per member, six-month trend, and
 * modules (for a project) or projects (workspace-wide, [projectId] null).
 */
@Composable
fun TaskStatsSections(projectId: String?, t: com.kairso.app.data.api.generated.TaskStatsTotalsResponse?, members: List<com.kairso.app.data.api.generated.TaskStatsMemberResponse>) {
    SectionHeader(stringResource(R.string.stats_by_priority))
    KCard(Modifier.padding(horizontal = 16.dp)) {
        val byLevel = listOf(t?.priority4, t?.priority3, t?.priority2, t?.priority1).map { it ?: 0 }
        val max = byLevel.max().coerceAtLeast(1)
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            PRIORITY_LEVELS.forEach { l -> StatBar(stringResource(priorityLabelRes(l)), byLevel[l].toDouble(), max.toDouble(), priorityHue(K.colors, l).vivid, byLevel[l].toString()) }
        }
    }
    if (members.isNotEmpty()) {
        SectionHeader(stringResource(R.string.stats_est_by_member))
        KCard(Modifier.padding(horizontal = 16.dp)) {
            val rows = members.map { it.memberName.orEmpty() to (it.totalEstimation ?: 0.0) }.sortedByDescending { it.second }.take(8)
            Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                val max = rows.maxOf { it.second }.coerceAtLeast(1.0)
                rows.forEach { (name, h) -> StatBar(name, h, max, K.colors.chart2, fmtHours(h)) }
            }
        }
    }
    SectionHeader(stringResource(R.string.stats_trend))
    KCard(Modifier.padding(horizontal = 16.dp)) { ProjectTrend(projectId) }
    if (projectId != null) ModuleBreakdown(projectId) else ProjectBreakdown()
}

/** One labelled horizontal bar, value text on the right. */
@Composable
private fun StatBar(label: String, value: Double, max: Double, color: androidx.compose.ui.graphics.Color, valueText: String) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(label, style = MaterialTheme.typography.bodySmall, modifier = Modifier.weight(1f), maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
            Mono(valueText, color = K.colors.ink)
        }
        Box(Modifier.fillMaxWidth().height(8.dp).clip(RoundedCornerShape(4.dp)).background(K.colors.border)) {
            if (value > 0) Box(Modifier.fillMaxWidth((value / max).toFloat().coerceIn(0.02f, 1f)).height(8.dp).clip(RoundedCornerShape(4.dp)).background(color))
        }
    }
}

/** Tasks created vs done over the last six months, as paired columns. */
@Composable
private fun ProjectTrend(projectId: String?) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val months = remember { (5 downTo 0).map { LocalDate.now().withDayOfMonth(1).minusMonths(it.toLong()) } }
    val data = rememberQuery(projectId ?: ws.id, "trend", topics = setOf(Topic.TASKS)) {
        coroutineScope {
            months.map { m -> async { app.api.getTaskStatistics(ws.id, projectId = projectId, month = monthKey(m)).totals } }.awaitAll()
        }
    }
    val totals = data.data
    if (totals == null) { LoadingBox(); return }
    val max = totals.maxOf { maxOf(it?.totalTasks ?: 0L, (it?.done ?: 0).toLong()) }.coerceAtLeast(1L).toFloat()
    Column(Modifier.padding(14.dp)) {
        Row(Modifier.fillMaxWidth().height(120.dp), horizontalArrangement = Arrangement.SpaceEvenly, verticalAlignment = Alignment.Bottom) {
            totals.forEach { t ->
                Row(horizontalArrangement = Arrangement.spacedBy(3.dp), verticalAlignment = Alignment.Bottom) {
                    Box(Modifier.width(10.dp).fillMaxHeight(((t?.totalTasks ?: 0L) / max).coerceAtLeast(0.02f)).clip(RoundedCornerShape(topStart = 3.dp, topEnd = 3.dp)).background(K.colors.chart1))
                    Box(Modifier.width(10.dp).fillMaxHeight(((t?.done ?: 0) / max).coerceAtLeast(0.02f)).clip(RoundedCornerShape(topStart = 3.dp, topEnd = 3.dp)).background(K.colors.chart2))
                }
            }
        }
        Row(Modifier.fillMaxWidth().padding(top = 4.dp), horizontalArrangement = Arrangement.SpaceEvenly) {
            months.forEach { m -> Text("T${m.monthValue}", style = MaterialTheme.typography.labelSmall, color = K.colors.inkFaint) }
        }
        Row(Modifier.padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
            listOf(stringResource(R.string.stats_total_tasks) to K.colors.chart1, stringResource(R.string.stats_done) to K.colors.chart2).forEach { (l, c) ->
                Box(Modifier.size(8.dp).clip(RoundedCornerShape(2.dp)).background(c))
                Text(l, style = MaterialTheme.typography.labelSmall, color = K.colors.inkMuted)
            }
        }
    }
}

/** Task count per project, for the workspace-wide view. */
@Composable
private fun ProjectBreakdown() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val data = rememberQuery(ws.id, "projects-stats", topics = setOf(Topic.TASKS, Topic.PROJECTS)) {
        coroutineScope {
            app.api.allProjects(ws.id).take(30).map { p ->
                async { p.name.orEmpty() to (app.api.getTaskStatistics(ws.id, projectId = p.id).totals?.totalTasks ?: 0L) }
            }.awaitAll().filter { it.second > 0 }.sortedByDescending { it.second }
        }
    }
    val rows = data.data ?: return
    if (rows.isEmpty()) return
    SectionHeader(stringResource(R.string.stats_by_project))
    KCard(Modifier.padding(horizontal = 16.dp)) {
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            val max = rows.maxOf { it.second }.toDouble()
            rows.forEach { (name, n) -> StatBar(name, n.toDouble(), max, K.colors.chart1, n.toString()) }
        }
    }
}

/** Task count per module (shown when the project has modules with tasks). */
@Composable
private fun ModuleBreakdown(projectId: String) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val data = rememberQuery(projectId, "modules-stats", topics = setOf(Topic.TASKS, Topic.MODULES)) {
        coroutineScope {
            app.api.allModules(projectId).map { m ->
                async { m.name.orEmpty() to (app.api.getTaskStatistics(ws.id, projectId = projectId, moduleId = m.id).totals?.totalTasks ?: 0L) }
            }.awaitAll().filter { it.second > 0 }.sortedByDescending { it.second }
        }
    }
    val rows = data.data ?: return
    if (rows.isEmpty()) return
    SectionHeader(stringResource(R.string.stats_by_module))
    KCard(Modifier.padding(horizontal = 16.dp)) {
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            val max = rows.maxOf { it.second }.toDouble()
            rows.forEach { (name, n) -> StatBar(name, n.toDouble(), max, K.colors.chart1, n.toString()) }
        }
    }
}

/** Stacked status distribution with 2px gaps (UI spec §5). */
@Composable
fun StatusBar(counts: List<Int>) {
    val total = counts.sum().coerceAtLeast(1)
    Row(Modifier.fillMaxWidth().padding(14.dp).height(10.dp).clip(RoundedCornerShape(5.dp)), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
        TASK_STATUSES.forEachIndexed { i, s ->
            if (counts[i] > 0) Box(Modifier.weight(counts[i].toFloat() / total).height(10.dp).background(statusColors(K.colors, s).dot))
        }
        if (counts.sum() == 0) Box(Modifier.weight(1f).height(10.dp).background(K.colors.border))
    }
}

