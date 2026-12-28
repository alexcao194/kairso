package com.kairso.app.feature.projects

import com.kairso.app.ui.icons.Solar
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.filled.Link
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.material3.MaterialTheme
import androidx.compose.foundation.layout.Row
import androidx.compose.ui.Alignment
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.UploadedFile
import com.kairso.app.data.api.generated.AddProjectMemberRequest
import com.kairso.app.data.api.generated.CreateProjectFileRequest
import com.kairso.app.data.api.generated.CreateProjectLinkRequest
import com.kairso.app.data.api.generated.CreateProjectNoteRequest
import com.kairso.app.data.api.generated.CreateProjectQuestionRequest
import com.kairso.app.data.api.generated.CreateTaskLabelRequest
import com.kairso.app.data.api.generated.ProjectResponse
import com.kairso.app.data.api.generated.ProjectRole
import com.kairso.app.data.api.generated.UpdateFeedbackSettingsRequest
import com.kairso.app.data.api.generated.UpdateProjectMemberRoleRequest
import com.kairso.app.data.api.generated.UpdateProjectNoteRequest
import com.kairso.app.data.api.generated.UpdateProjectRequest
import com.kairso.app.data.api.generated.UpdateTaskLabelRequest
import com.kairso.app.data.readPicked
import com.kairso.app.data.realtime.Topic
import com.kairso.app.data.upload
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.formatBytes
import com.kairso.app.domain.relativeTime
import com.kairso.app.domain.roleRes
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.ChipRow
import com.kairso.app.ui.components.ColorSwatches
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.FormDialog
import com.kairso.app.ui.components.FormField
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.LabelChip
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LoadingBox
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.MarkdownText
import com.kairso.app.ui.components.OptionsSheet
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.SheetOption
import com.kairso.app.ui.components.SwitchRow
import com.kairso.app.ui.components.TextFieldDialog
import com.kairso.app.ui.components.copyText
import com.kairso.app.ui.components.openUrl
import com.kairso.app.ui.components.plainText
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.K
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope

/** A note, link or file, whatever it belongs to (project or workspace). */
data class Resource(val id: String, val title: String, val body: String?, val url: String?, val meta: String)

class ResourceSource(
    val notes: suspend () -> List<Resource>,
    val links: suspend () -> List<Resource>,
    val files: suspend () -> List<Resource>,
    val createNote: suspend (title: String, content: String) -> Unit,
    val updateNote: suspend (id: String, title: String, content: String) -> Unit,
    val deleteNote: suspend (id: String) -> Unit,
    val createLink: suspend (title: String, url: String) -> Unit,
    val deleteLink: suspend (id: String) -> Unit,
    val uploadKind: String,
    val owner: String?,
    val createFile: suspend (UploadedFile) -> Unit,
    val deleteFile: suspend (id: String) -> Unit,
    /** Meeting minutes, read-only here (they open in the meetings screen); null hides the tab. */
    val meetings: (suspend () -> List<Resource>)? = null,
)

/** Notes / Links / Files with create, edit and delete. */
@Composable
fun ResourcesPane(key: String, source: ResourceSource) {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val nav = LocalNav.current
    val actions = rememberActions()
    var tab by rememberSaveable { mutableStateOf("notes") }
    val data = rememberQuery(key, tab, topics = setOf(Topic.RESOURCES, Topic.MEETINGS)) {
        when (tab) {
            "links" -> source.links()
            "files" -> source.files()
            "meetings" -> source.meetings?.invoke().orEmpty()
            else -> source.notes()
        }
    }
    var editing by remember { mutableStateOf<Resource?>(null) }
    var creating by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf<Resource?>(null) }
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) actions.run { source.createFile(app.upload(readPicked(ctx, uri), source.uploadKind, source.owner)); data.refresh() }
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 32.dp)) {
        item {
            ChipRow(listOfNotNull("notes", "links", "files", "meetings".takeIf { source.meetings != null }), tab, label = {
                stringResource(when (it) { "links" -> R.string.res_links; "files" -> R.string.res_files; "meetings" -> R.string.res_meetings; else -> R.string.res_notes })
            }, onSelect = { tab = it })
        }
        item {
            TextButton(
                onClick = { when (tab) { "files" -> picker.launch("*/*"); "meetings" -> nav.go("meetings"); else -> creating = true } },
                enabled = !actions.busy, modifier = Modifier.padding(horizontal = 8.dp),
            ) {
                Icon(Solar.Add, null); Spacer(Modifier.width(4.dp))
                Text(stringResource(when (tab) { "links" -> R.string.res_new_link; "files" -> R.string.common_upload; "meetings" -> R.string.meetings_new; else -> R.string.res_new_note }))
            }
        }
        val list = data.data
        if (list == null) item { LoadingBox() }
        else {
            if (list.isEmpty()) item {
                EmptyState(stringResource(when (tab) { "links" -> R.string.res_empty_links; "files" -> R.string.res_empty_files; "meetings" -> R.string.res_empty_meetings; else -> R.string.res_empty_notes }))
            }
            items(list, key = { it.id }) { r ->
                ListRow(
                    r.title,
                    subtitle = listOfNotNull(if (tab == "notes") plainText(r.body).take(120) else r.url?.takeIf { tab == "links" }, r.meta).joinToString("\n"),
                    leading = {
                        Icon(
                            when (tab) { "links" -> Solar.Link; "files" -> Solar.File; "meetings" -> Solar.Notes; else -> Solar.Document },
                            null, tint = K.colors.accent,
                        )
                    },
                    trailing = if (tab == "meetings") null else ({ IconButton(onClick = { deleting = r }) { Icon(Solar.Trash, stringResource(R.string.common_delete), tint = K.colors.inkFaint) } }),
                    onClick = { when (tab) { "notes" -> editing = r; "meetings" -> nav.meeting(r.id); else -> openUrl(ctx, r.url) } },
                )
                KDivider(start = 56.dp)
            }
        }
    }
    if (creating || editing != null) {
        val e = editing
        val isLink = tab == "links"
        FormDialog(
            stringResource(if (e != null) R.string.common_edit else if (isLink) R.string.res_new_link else R.string.res_new_note),
            listOf(
                FormField("title", stringResource(R.string.common_title), e?.title.orEmpty(), required = true),
                if (isLink) FormField("body", stringResource(R.string.common_url), keyboard = KeyboardType.Uri, required = true)
                else FormField("body", stringResource(R.string.common_content), e?.body.orEmpty(), multiline = true),
            ),
            onDismiss = { creating = false; editing = null },
        ) { v ->
            actions.run {
                when {
                    isLink -> source.createLink(v.getValue("title"), v.getValue("body"))
                    e != null -> source.updateNote(e.id, v.getValue("title"), v.getValue("body"))
                    else -> source.createNote(v.getValue("title"), v.getValue("body"))
                }
                data.refresh()
            }
        }
    }
    deleting?.let { r ->
        ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { deleting = null }, onConfirm = {
            actions.run {
                when (tab) {
                    "links" -> source.deleteLink(r.id)
                    "files" -> source.deleteFile(r.id)
                    else -> source.deleteNote(r.id)
                }
                data.refresh()
            }
        })
    }
}

@Composable
fun ProjectResourcesTab(projectId: String) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current.id
    val api = app.api
    val source = remember(projectId) {
        ResourceSource(
            notes = { api.listProjectNotes(ws, projectId, limit = 100).items.orEmpty().map { Resource(it.id.orEmpty(), it.title.orEmpty(), it.content, null, "${it.createdBy?.name.orEmpty()} · ${fmtDate(it.updatedAt)}") } },
            links = { api.listProjectLinks(ws, projectId, limit = 100).items.orEmpty().map { Resource(it.id.orEmpty(), it.title.orEmpty(), null, it.url, it.createdBy?.name.orEmpty()) } },
            files = { api.listProjectFiles(ws, projectId, limit = 100).items.orEmpty().map { Resource(it.id.orEmpty(), it.title ?: it.fileName.orEmpty(), null, it.fileUrl, "${formatBytes(it.sizeBytes)} · ${fmtDate(it.createdAt)}") } },
            createNote = { t, c -> api.createProjectNote(ws, projectId, CreateProjectNoteRequest(content = c, title = t)) },
            updateNote = { id, t, c -> api.updateProjectNote(ws, projectId, id, UpdateProjectNoteRequest(content = c, title = t)) },
            deleteNote = { api.deleteProjectNote(ws, projectId, it) },
            createLink = { t, u -> api.createProjectLink(ws, projectId, CreateProjectLinkRequest(title = t, url = u)) },
            deleteLink = { api.deleteProjectLink(ws, projectId, it) },
            uploadKind = "project_file", owner = projectId,
            createFile = { f -> api.createProjectFile(ws, projectId, CreateProjectFileRequest(f.contentType, f.fileName, f.fileUrl, f.sizeBytes, f.fileName)) },
            deleteFile = { api.deleteProjectFile(ws, projectId, it) },
            meetings = {
                api.listMeetings(ws, projectId = projectId, limit = 100).items.orEmpty().map {
                    Resource(it.id.orEmpty(), it.title.orEmpty(), null, null, fmtDate(it.meetingDate ?: it.createdAt))
                }
            },
        )
    }
    ResourcesPane("project:$projectId", source)
}

private val LABEL_COLORS = listOf("#3B82F6", "#8B5CF6", "#EC4899", "#F43F5E", "#F97316", "#F59E0B", "#10B981", "#14B8A6", "#06B6D4", "#64748B")

private data class ProjectSettingsData(
    val members: com.kairso.app.data.api.generated.ListProjectMembersResponse,
    val labels: List<com.kairso.app.data.api.generated.TaskLabelResponse>,
    val feedback: com.kairso.app.data.api.generated.FeedbackSettingsResponse?,
    val questions: List<com.kairso.app.data.api.generated.ProjectQuestionResponse>,
    val history: List<com.kairso.app.data.api.generated.ProjectHistoryResponse>,
)

@Composable
fun ProjectSettingsTab(projectId: String, project: ProjectResponse?) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    val data = rememberQuery(projectId, topics = setOf(Topic.MEMBERS, Topic.LABELS, Topic.FEEDBACK, Topic.PROJECTS)) {
        coroutineScope {
            val members = async { app.api.listProjectMembers(ws.id, projectId, limit = 200, includeAvailable = true) }
            val labels = async { app.api.listTaskLabels(ws.id, projectId, limit = 200).items.orEmpty() }
            val fb = async { runCatching { app.api.getFeedbackSettings(ws.id, projectId) }.getOrNull() }
            val questions = async { runCatching { app.api.listProjectQuestions(ws.id, projectId) }.getOrDefault(emptyList()) }
            val history = async { runCatching { app.api.listProjectUpdateHistory(ws.id, projectId, limit = 20).items.orEmpty() }.getOrDefault(emptyList()) }
            ProjectSettingsData(members.await(), labels.await(), fb.await(), questions.await(), history.await())
        }
    }
    var dialog by remember { mutableStateOf<String?>(null) }
    var target by remember { mutableStateOf<String?>(null) }
    var transferTargets by remember { mutableStateOf(emptyList<com.kairso.app.data.api.generated.TransferTargetResponse>()) }
    var transferPreview by remember { mutableStateOf<com.kairso.app.data.api.generated.ProjectTransferPreviewResponse?>(null) }
    val avatarPicker = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) actions.run {
            val f = app.upload(readPicked(ctx, uri), "project_file", projectId)
            app.api.updateProject(ws.id, projectId, UpdateProjectRequest(avatar = f.fileUrl))
            app.realtime.invalidate(Topic.PROJECTS)
        }
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        val d = data.data
        if (d == null) {
            item { LoadingBox() }
            return@LazyColumn
        }
        val (members, labels, fb, questions, history) = d
        // Same rules as the server (project/authorize.go).
        val myRole = members.items.orEmpty().firstOrNull { it.userId == ws.me?.id }?.role
        val canDelete = ws.isAdmin || myRole == ProjectRole.Holder
        val canEdit = canDelete || myRole == ProjectRole.Admin

        item {
            SectionHeader(stringResource(R.string.settings_workspace_general))
            KCard(Modifier.padding(horizontal = 16.dp)) {
                if (canEdit) {
                    ListRow(
                        stringResource(R.string.project_change_avatar),
                        leading = { Avatar(project?.name, url = project?.avatar, size = 36.dp) },
                        onClick = { avatarPicker.launch("image/*") },
                    )
                    KDivider()
                    ListRow(stringResource(R.string.project_rename), subtitle = project?.name, onClick = { dialog = "rename" })
                } else ListRow(project?.name.orEmpty(), leading = { Avatar(project?.name, url = project?.avatar, size = 36.dp) })
            }
        }
        item {
            SectionHeader(stringResource(R.string.project_members), count = members.items.orEmpty().size, action = {
                TextButton(onClick = { dialog = "addMember" }) { Text(stringResource(R.string.project_add_member)) }
            })
            KCard(Modifier.padding(horizontal = 16.dp)) {
                members.items.orEmpty().forEachIndexed { i, m ->
                    if (i > 0) KDivider(start = 60.dp)
                    ListRow(
                        m.userName.orEmpty(), subtitle = stringResource(roleRes(m.role?.value)),
                        leading = { Avatar(m.userName, url = m.userAvatar, size = 32.dp, profileId = m.userId) },
                        onClick = { target = m.userId; dialog = "member" },
                    )
                }
            }
        }
        item {
            SectionHeader(stringResource(R.string.project_labels), count = labels.size, action = {
                TextButton(onClick = { target = null; dialog = "label" }) { Text(stringResource(R.string.project_new_label)) }
            })
            KCard(Modifier.padding(horizontal = 16.dp)) {
                if (labels.isEmpty()) EmptyState(stringResource(R.string.labels_empty))
                labels.forEachIndexed { i, l ->
                    if (i > 0) KDivider()
                    ListRow(l.name.orEmpty(), leading = { LabelChip(l.name, l.color) }, onClick = { target = l.id; dialog = "label" })
                }
            }
        }
        item {
            SectionHeader(stringResource(R.string.project_feedback_link))
            KCard(Modifier.padding(horizontal = 16.dp)) {
                SwitchRow(stringResource(R.string.project_feedback_link), fb?.enabled == true, onChange = { on ->
                    actions.run { if (on) app.api.enableProjectFeedback(ws.id, projectId) else app.api.disableProjectFeedback(ws.id, projectId); data.refresh() }
                }, subtitle = stringResource(R.string.project_feedback_link_hint))
                if (fb?.enabled == true && fb.token != null) {
                    val link = "${app.session.current.serverUrl}/f/${fb.token}"
                    ListRow(link, trailing = { Icon(Solar.Copy, null, tint = K.colors.inkFaint) }, onClick = { copyText(ctx, link) })
                    SwitchRow(stringResource(R.string.project_feedback_show_timeline), fb.showModuleTimeline == true, onChange = { on ->
                        actions.run { app.api.setFeedbackShowTimeline(ws.id, projectId, UpdateFeedbackSettingsRequest(showModuleTimeline = on)); data.refresh() }
                    })
                    ListRow(stringResource(R.string.project_feedback_regenerate), leading = { Icon(Solar.Refresh, null) }, onClick = {
                        actions.run { app.api.regenerateFeedbackLink(ws.id, projectId); data.refresh() }
                    })
                }
            }
        }
        item {
            SectionHeader(stringResource(R.string.project_questions), count = questions.size, action = {
                TextButton(onClick = { dialog = "question" }) { Text(stringResource(R.string.project_new_question)) }
            })
            KCard(Modifier.padding(horizontal = 16.dp)) {
                if (questions.isEmpty()) EmptyState(stringResource(R.string.common_empty))
                questions.forEachIndexed { i, q ->
                    if (i > 0) KDivider()
                    Column(Modifier.padding(horizontal = 14.dp, vertical = 10.dp)) {
                        Text(q.question.orEmpty(), fontWeight = androidx.compose.ui.text.font.FontWeight.Medium)
                        // Every answer (one per person), each removable so that person can answer again.
                        val answers = q.answers.orEmpty()
                        if (answers.isEmpty()) Text(stringResource(R.string.project_question_unanswered), color = K.colors.inkFaint)
                        answers.forEach { a ->
                            Row(Modifier.padding(top = 6.dp), verticalAlignment = Alignment.Top) {
                                Column(Modifier.weight(1f)) {
                                    Text(stringResource(R.string.project_question_answered, listOfNotNull(a.answeredByName, a.answeredByCompany?.ifBlank { null }).joinToString(" · ")), color = K.colors.inkFaint, style = MaterialTheme.typography.bodySmall)
                                    MarkdownText(a.answer)
                                }
                                IconButton(onClick = { actions.run { app.api.deleteProjectQuestionAnswer(q.id.orEmpty(), a.id.orEmpty()); data.refresh() } }) {
                                    Icon(Solar.Trash, stringResource(R.string.common_delete), tint = K.colors.inkFaint)
                                }
                            }
                        }
                        TextButton(onClick = { actions.run { app.api.deleteProjectQuestion(q.id.orEmpty()); data.refresh() } }) {
                            Text(stringResource(R.string.common_delete), color = K.colors.danger)
                        }
                    }
                }
            }
        }
        item {
            SectionHeader(stringResource(R.string.project_history))
            KCard(Modifier.padding(horizontal = 16.dp)) {
                if (history.isEmpty()) EmptyState(stringResource(R.string.task_no_history))
                history.forEachIndexed { i, h ->
                    if (i > 0) KDivider()
                    ListRow(
                        stringResource(R.string.common_changed_from_to, h.field.orEmpty(), h.oldValue ?: "—", h.newValue ?: "—"),
                        subtitle = "${h.changedBy?.name.orEmpty()} · ${relativeTime(h.createdAt)}", titleMaxLines = 3,
                    )
                }
            }
        }
        if (ws.isAdmin) item {
            SectionHeader(stringResource(R.string.project_transfer))
            KCard(Modifier.padding(horizontal = 16.dp)) {
                ListRow(stringResource(R.string.project_transfer_confirm), onClick = {
                    actions.run { transferTargets = app.api.listTransferTargets(ws.id).items.orEmpty(); dialog = "transfer" }
                })
            }
        }
        if (canDelete) item {
            SectionHeader(stringResource(R.string.project_delete))
            KCard(Modifier.padding(horizontal = 16.dp)) {
                ListRow(stringResource(R.string.project_delete), leading = { Icon(Solar.Trash, null, tint = K.colors.danger) }, onClick = { dialog = "delete" })
            }
        }

    }

    // Dialogs sit outside the list: inside a LazyColumn item they were only composed once that
    // last item was scrolled into view, so "Đổi tên", "Thêm thành viên"… seemed to do nothing.
    val d = data.data ?: return
    val (members, labels, _, _, _) = d
        when (dialog) {
            "rename" -> TextFieldDialog(stringResource(R.string.project_rename), stringResource(R.string.common_name), project?.name.orEmpty(), onDismiss = { dialog = null }) {
                actions.run { app.api.updateProject(ws.id, projectId, UpdateProjectRequest(name = it)); app.realtime.invalidate(Topic.PROJECTS) }
            }
            "addMember" -> OptionsSheet(
                stringResource(R.string.project_add_member),
                members.availableMembers.orEmpty().map { SheetOption(it.userId.orEmpty(), it.userName.orEmpty(), leading = { Avatar(it.userName, url = it.userAvatar, size = 30.dp) }) },
                onDismiss = { if (dialog == "addMember") dialog = null },
            ) { uid -> target = uid; dialog = "addMemberRole" }
            // Second step: the role, as on the web (Thành viên / Quản trị viên).
            "addMemberRole" -> OptionsSheet(
                stringResource(R.string.project_member_role),
                listOf(ProjectRole.Member, ProjectRole.Admin).map { SheetOption(it, stringResource(roleRes(it.value))) },
                onDismiss = { dialog = null },
            ) { role -> actions.run { app.api.addMemberToProject(ws.id, projectId, AddProjectMemberRequest(role = role, userId = target.orEmpty())); data.refresh() } }
            "member" -> {
                val m = members.items.orEmpty().firstOrNull { it.userId == target }
                OptionsSheet(
                    m?.userName.orEmpty(),
                    ProjectRole.entries.map { SheetOption<ProjectRole?>(it, stringResource(roleRes(it.value))) } + SheetOption<ProjectRole?>(null, stringResource(R.string.settings_remove_member)),
                    selected = m?.role, onDismiss = { dialog = null },
                ) { role ->
                    actions.run {
                        if (role == null) app.api.removeMemberFromProject(ws.id, projectId, target.orEmpty())
                        else app.api.updateProjectMemberRole(ws.id, projectId, target.orEmpty(), UpdateProjectMemberRoleRequest(role = role))
                        data.refresh()
                    }
                }
            }
            "label" -> {
                val l = labels.firstOrNull { it.id == target }
                var color by remember(target) { mutableStateOf(l?.color ?: LABEL_COLORS.first()) }
                FormDialog(
                    stringResource(if (l == null) R.string.project_new_label else R.string.common_edit),
                    listOf(FormField("name", stringResource(R.string.common_name), l?.name.orEmpty(), required = true)),
                    onDismiss = { dialog = null },
                    extra = {
                        Text(stringResource(R.string.label_color), style = MaterialTheme.typography.labelLarge)
                        ColorSwatches(LABEL_COLORS, color) { color = it }
                        if (l != null) TextButton(onClick = {
                            actions.run { app.api.deleteTaskLabel(l.id.orEmpty()); data.refresh() }; dialog = null
                        }) { Text(stringResource(R.string.common_delete), color = K.colors.danger) }
                    },
                ) { v ->
                    actions.run {
                        if (l == null) app.api.createTaskLabel(ws.id, projectId, CreateTaskLabelRequest(color = color, name = v["name"]))
                        else app.api.updateTaskLabel(l.id.orEmpty(), UpdateTaskLabelRequest(color = color, name = v["name"]))
                        data.refresh()
                    }
                }
            }
            "question" -> TextFieldDialog(stringResource(R.string.project_new_question), stringResource(R.string.common_content), multiline = true, onDismiss = { dialog = null }) {
                actions.run { app.api.createProjectQuestion(ws.id, projectId, CreateProjectQuestionRequest(question = it)); data.refresh() }
            }
            "transfer" -> if (transferTargets.isEmpty()) InfoDialog(stringResource(R.string.project_transfer), stringResource(R.string.project_transfer_none)) { dialog = null }
            else OptionsSheet(
                stringResource(R.string.project_transfer),
                transferTargets.map { w -> SheetOption(w.id.orEmpty(), w.name.orEmpty(), leading = { Avatar(w.name, url = w.avatar, size = 30.dp) }) },
                onDismiss = { if (dialog == "transfer") dialog = null },
            ) { id -> actions.run { transferPreview = app.api.previewTransfer(ws.id, projectId, id); target = id; dialog = "transferConfirm" } }
            "transferConfirm" -> transferPreview?.let { p ->
                ConfirmDialog(
                    listOfNotNull(
                        stringResource(R.string.project_transfer_moves, p.moduleCount ?: 0, p.taskCount ?: 0, p.fileCount ?: 0, p.meetingCount ?: 0, p.quoteCount ?: 0),
                        p.renumberedQuoteCount?.takeIf { it > 0 }?.let { stringResource(R.string.project_transfer_renumbered, it) },
                        p.leavingMembers?.takeIf { it.isNotEmpty() }?.let { m -> stringResource(R.string.project_transfer_leaving, m.joinToString(", ") { it.userName.orEmpty() }) },
                    ).joinToString("\n\n"),
                    title = transferTargets.firstOrNull { it.id == target }?.name,
                    confirmLabel = stringResource(R.string.project_transfer_confirm),
                    danger = false,
                    onDismiss = { dialog = null },
                    onConfirm = {
                        actions.run {
                            app.api.transferProject(ws.id, projectId, com.kairso.app.data.api.generated.TransferProjectRequest(targetWorkspaceId = target))
                            app.realtime.invalidate(Topic.PROJECTS); nav.back()
                        }
                    },
                )
            }
            "delete" -> ConfirmDialog(stringResource(R.string.project_delete_confirm), onDismiss = { dialog = null }, onConfirm = {
                actions.run { app.api.deleteProject(ws.id, projectId); app.realtime.invalidate(Topic.PROJECTS); nav.back() }
            })
        }
}

@Composable
private fun InfoDialog(title: String, text: String, onDismiss: () -> Unit) {
    androidx.compose.material3.AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = { Text(text) },
        confirmButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.common_close)) } },
    )
}
