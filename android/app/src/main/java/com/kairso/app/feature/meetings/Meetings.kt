package com.kairso.app.feature.meetings

import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.components.KFab
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.InputChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.material3.AlertDialog
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.runtime.DisposableEffect
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import com.kairso.app.R
import com.kairso.app.data.allMembers
import com.kairso.app.data.allProjects
import com.kairso.app.data.api.generated.MeetingItem
import com.kairso.app.data.api.generated.MeetingItemStatus
import com.kairso.app.data.api.generated.MeetingParticipant
import com.kairso.app.data.api.generated.MeetingSection
import com.kairso.app.data.api.generated.ParticipantKind
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.parseDate
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.DateField
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LoadingBox
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.OptionsSheet
import com.kairso.app.ui.components.Page
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PrimaryButton
import com.kairso.app.ui.components.PropertyRow
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.SheetOption
import com.kairso.app.ui.components.TextFieldDialog
import com.kairso.app.ui.components.loadMoreItem
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberPaged
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.components.shareBytes
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.K

@Composable
fun MeetingsScreen() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    var query by rememberSaveable { mutableStateOf("") }
    val list = rememberPaged(ws.id, query, topics = setOf(Topic.MEETINGS)) { page ->
        app.api.listMeetings(ws.id, q = query.ifBlank { null }, limit = 30, page = page).let { Page(it.items.orEmpty(), it.hasMore == true) }
    }
    val projects = rememberQuery(ws.id) { app.api.allProjects(ws.id).associate { it.id to it.name } }
    Scaffold(
        topBar = { KTopBar(stringResource(R.string.meetings_title), onBack = { nav.back() }) },
        floatingActionButton = { KFab(stringResource(R.string.meetings_new)) { nav.meeting("new") } },
        containerColor = K.colors.surface,
    ) { pad ->
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp)) {
            item {
                OutlinedTextField(
                    query, { query = it }, singleLine = true, placeholder = { Text(stringResource(R.string.common_search)) },
                    leadingIcon = { Icon(Solar.Search, null) }, modifier = Modifier.fillMaxWidth().padding(16.dp),
                )
            }
            if (list.items.isEmpty() && !list.loading) item { EmptyState(stringResource(R.string.meetings_empty), icon = Solar.Document) }
            items(list.items, key = { it.id.orEmpty() }) { m ->
                ListRow(
                    m.title.orEmpty(),
                    subtitle = listOfNotNull(fmtDate(m.meetingDate), projects.data?.get(m.projectId), m.location, pluralStringResource(R.plurals.meeting_items_count, m.items.orEmpty().size, m.items.orEmpty().size)).joinToString(" · "),
                    onClick = { nav.meeting(m.id.orEmpty()) },
                )
                KDivider()
            }
            loadMoreItem(list)
        }
    }
}

private fun sectionRes(s: MeetingSection?) = when (s) {
    MeetingSection.Deployed -> R.string.meeting_section_deployed
    MeetingSection.Backlog -> R.string.meeting_section_backlog
    else -> R.string.meeting_section_planned
}

/** Create (`meetingId == "new"`) or edit meeting minutes. */
@Composable
fun MeetingDetailScreen(meetingId: String) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val ctx = LocalContext.current
    val meetingFile = stringResource(R.string.file_meeting)
    val res = LocalResources.current
    val actions = rememberActions()
    val me = ws.me?.id.orEmpty()
    // Survives rotation: minutes started as "new" keep the id they got while being typed.
    var savedId by rememberSaveable { mutableStateOf(meetingId.takeIf { it != "new" }) }
    val editing = remember(ws.id, me) { MeetingEditing(app, ctx, ws.id, me, savedId) }
    DisposableEffect(editing) { onDispose { editing.close() } }
    LifecycleEventEffect(Lifecycle.Event.ON_STOP) { editing.flush() }
    LaunchedEffect(editing.meetingId) { savedId = editing.meetingId }
    val id = editing.meetingId
    val isNew = id == null
    val draft = editing.draft
    val title = draft.title
    val items = draft.items
    val meeting = rememberQuery(editing, id, topics = setOf(Topic.MEETINGS)) { id?.let { app.api.getMeeting(it) } }
    LaunchedEffect(meeting.data) { meeting.data?.let { editing.receive(it) } }
    val projects = rememberQuery(ws.id) { app.api.allProjects(ws.id) }

    var menu by remember { mutableStateOf(false) }
    var exportMenu by remember { mutableStateOf(false) }
    var dialog by remember { mutableStateOf<String?>(null) }
    var editingItem by remember { mutableStateOf<String?>(null) }
    /** Exports and signatures work on what the server has. */
    suspend fun synced(): String {
        if (!editing.signed && editing.pending && !editing.save()) error(res.getString(R.string.meeting_draft_failed))
        return editing.meetingId.orEmpty()
    }

    Scaffold(
        topBar = {
            KTopBar(
                if (isNew) stringResource(R.string.meetings_new) else title.ifBlank { stringResource(R.string.meetings_title) },
                onBack = { nav.back() },
                actions = {
                    if (!isNew) {
                        // Export gets its own visible button (it used to hide in the "⋯" menu).
                        IconButton(onClick = { exportMenu = true }) { Icon(Solar.Download, stringResource(R.string.meetings_export)) }
                        DropdownMenu(exportMenu, { exportMenu = false }) {
                            DropdownMenuItem(text = { Text(stringResource(R.string.common_export_pdf)) }, onClick = {
                                exportMenu = false; actions.run { shareBytes(ctx, app.api.exportMeetingPdf(synced()), "${title.ifBlank { meetingFile }}.pdf", "application/pdf") }
                            })
                            DropdownMenuItem(text = { Text(stringResource(R.string.common_export_excel)) }, onClick = {
                                exportMenu = false
                                actions.run { shareBytes(ctx, app.api.exportMeeting(synced()), "${title.ifBlank { meetingFile }}.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet") }
                            })
                        }
                        IconButton(onClick = { menu = true }) { Icon(Solar.MenuDots, stringResource(R.string.common_more)) }
                        DropdownMenu(menu, { menu = false }) {
                            val m = editing.meeting
                            listOf("preparer" to R.string.sign_preparer, "controller" to R.string.sign_controller).forEach { (role, label) ->
                                val signed = m?.signatures.orEmpty().any { it.role == role && it.userId == ws.me?.id }
                                DropdownMenuItem(text = { Text(stringResource(if (signed) R.string.sign_remove else label)) }, onClick = {
                                    menu = false
                                    actions.run { synced().let { editing.receive(if (signed) app.api.unsignMeeting(it, role) else app.api.signMeeting(it, role)) } }
                                })
                            }
                            DropdownMenuItem(text = { Text(stringResource(R.string.common_delete), color = K.colors.danger) }, onClick = { menu = false; dialog = "delete" })
                        }
                    }
                },
            )
        },
        bottomBar = {
            Column(Modifier.fillMaxWidth().padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    val failed = editing.state == SaveState.Failed
                    val status = when {
                        failed -> R.string.meeting_draft_failed
                        editing.pending && editing.signed -> R.string.meeting_draft_signed
                        editing.pending && title.isBlank() -> R.string.meeting_draft_need_title
                        editing.pending || editing.state == SaveState.Saving -> R.string.meeting_draft_saving
                        draft.items.any { !it.isBlankRow && it.content.isNullOrBlank() } -> R.string.meeting_draft_empty_row
                        isNew -> R.string.meeting_draft_hint
                        else -> R.string.meeting_draft_saved
                    }
                    val restored = if (editing.restored && editing.localOnly && !failed) stringResource(R.string.meeting_draft_restored) + " " else ""
                    Text(
                        restored + stringResource(status), Modifier.weight(1f), style = MaterialTheme.typography.bodySmall,
                        color = if (failed) K.colors.danger else K.colors.inkMuted,
                    )
                    if (editing.localOnly) TextButton(onClick = { dialog = "discard" }) { Text(stringResource(R.string.meeting_draft_discard)) }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    com.kairso.app.ui.components.SecondaryButton(stringResource(R.string.common_close), onClick = { nav.back() }, modifier = Modifier.weight(1f))
                    PrimaryButton(
                        stringResource(R.string.common_save), enabled = title.isNotBlank() && editing.pending && editing.state != SaveState.Saving,
                        modifier = Modifier.weight(1f),
                        onClick = { actions.run(successMessage = res.getString(R.string.common_saved)) { editing.save().also { ok -> if (!ok) throw editing.error ?: IllegalStateException() } } },
                    )
                }
            }
        },
        containerColor = K.colors.bg,
    ) { pad ->
        if (!editing.loaded) {
            LoadingBox(Modifier.padding(pad))
            return@Scaffold
        }
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
            item {
                KCard(Modifier.padding(16.dp)) {
                    Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(title, { v -> editing.edit { it.copy(title = v) } }, label = { Text(stringResource(R.string.common_title)) }, modifier = Modifier.fillMaxWidth())
                        OutlinedTextField(draft.location, { v -> editing.edit { it.copy(location = v) } }, label = { Text(stringResource(R.string.meeting_location)) }, modifier = Modifier.fillMaxWidth())
                    }
                    DateField(stringResource(R.string.meeting_date), parseDate(draft.date), { d -> if (d != null) editing.edit { it.copy(date = d.toString()) } }, clearable = false)
                    PropertyRow(stringResource(R.string.meeting_project), onClick = { dialog = "project" }) {
                        Text(projects.data.orEmpty().firstOrNull { it.id == draft.projectId }?.name ?: "—")
                    }
                }
            }
            item { ParticipantsBlock(stringResource(R.string.meeting_attendees), draft.attendees, { i -> editing.edit { d -> d.copy(attendees = d.attendees.filterIndexed { n, _ -> n != i }) } }) { dialog = "attendee" } }
            item { ParticipantsBlock(stringResource(R.string.meeting_recorders), draft.recorders, { i -> editing.edit { d -> d.copy(recorders = d.recorders.filterIndexed { n, _ -> n != i }) } }) { dialog = "recorder" } }
            item {
                SectionHeader(stringResource(R.string.meeting_summary))
                OutlinedTextField(draft.summary, { v -> editing.edit { it.copy(summary = v) } }, minLines = 3, modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp))
            }
            listOf(MeetingSection.Deployed, MeetingSection.Planned, MeetingSection.Backlog).forEach { section ->
                val inSection = items.filter { (it.section ?: MeetingSection.Planned) == section }
                item(key = "s" + section.value) {
                    SectionHeader(stringResource(sectionRes(section)), count = inSection.size, action = {
                        TextButton(onClick = {
                            val added = newMeetingItem(section)
                            editing.edit { it.copy(items = it.items + added) }
                            editingItem = added.id
                        }) {
                            Text(stringResource(R.string.meeting_add_item))
                        }
                    })
                }
                items(inSection, key = { "i${it.id}" }) {
                    Row(Modifier.fillMaxWidth().clickable { editingItem = it.id }.padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(it.status == MeetingItemStatus.Done, onCheckedChange = { on ->
                            editing.editItem(it.id) { row -> row.copy(status = if (on) MeetingItemStatus.Done else MeetingItemStatus.Open) }
                        })
                        Column(Modifier.weight(1f)) {
                            Text(it.content.orEmpty().ifBlank { "—" })
                            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                if (!it.module.isNullOrBlank()) Mono(it.module)
                                if (it.priority == true) Pill(stringResource(R.string.meeting_item_priority), K.colors.rose)
                                it.tasks.orEmpty().forEach { t -> Mono(t.code.orEmpty(), color = K.colors.accentInk) }
                            }
                            if (!it.note.isNullOrBlank()) Text(it.note, style = MaterialTheme.typography.bodySmall, color = K.colors.inkMuted)
                        }
                    }
                    KDivider(start = 56.dp)
                }
            }
        }
    }

    editingItem?.let { rowId ->
        val row = items.firstOrNull { it.id == rowId }
        if (row == null) editingItem = null
        else MeetingItemDialog(
            row,
            onChange = { change -> editing.editItem(rowId, change) },
            onDelete = { editingItem = null; editing.edit { d -> d.copy(items = d.items.filter { it.id != rowId }) } },
            onDismiss = { editingItem = null; editing.edit { d -> d.copy(items = d.items.filterNot { it.id == rowId && it.isBlankRow }) } },
        )
    }
    when (dialog) {
        "project" -> OptionsSheet(
            stringResource(R.string.meeting_project),
            listOf(SheetOption<String?>(null, stringResource(R.string.common_none))) + projects.data.orEmpty().map { SheetOption<String?>(it.id, it.name.orEmpty()) },
            selected = draft.projectId, onDismiss = { dialog = null },
        ) { p -> editing.edit { it.copy(projectId = p) } }
        "attendee", "recorder" -> {
            val toAttendees = dialog == "attendee"
            val target = if (toAttendees) draft.attendees else draft.recorders
            fun add(p: MeetingParticipant) = editing.edit { if (toAttendees) it.copy(attendees = it.attendees + p) else it.copy(recorders = it.recorders + p) }
            val members = rememberQuery(ws.id) { app.api.allMembers(ws.id) }
            var typing by remember { mutableStateOf(false) }
            if (typing) TextFieldDialog(stringResource(R.string.meeting_add_person), stringResource(R.string.meeting_person_name), onDismiss = { dialog = null }) {
                add(MeetingParticipant(kind = ParticipantKind.Group, name = it))
            } else OptionsSheet(
                stringResource(R.string.meeting_add_person),
                listOf(SheetOption("", stringResource(R.string.meeting_person_name), leading = { Icon(Solar.Add, null) })) +
                    members.data.orEmpty().filter { m -> target.none { it.userId == m.userId } }.map { SheetOption(it.userId.orEmpty(), it.userName.orEmpty()) },
                onDismiss = { if (!typing) dialog = null },
            ) { id ->
                if (id.isEmpty()) typing = true
                else add(MeetingParticipant(kind = ParticipantKind.User, name = members.data.orEmpty().firstOrNull { it.userId == id }?.userName, userId = id))
            }
        }
        "delete" -> ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { dialog = null }, onConfirm = {
            actions.run { app.api.deleteMeeting(id.orEmpty()); editing.forget(); app.realtime.invalidate(Topic.MEETINGS); nav.back() }
        })
        "discard" -> ConfirmDialog(stringResource(R.string.meeting_draft_discard_confirm), onDismiss = { dialog = null }, onConfirm = { editing.discard() })
    }
}

/** Edits a row in place: every keystroke goes into the minutes, so dismissing the dialog loses nothing. */
@Composable
private fun MeetingItemDialog(item: MeetingItem, onChange: ((MeetingItem) -> MeetingItem) -> Unit, onDelete: () -> Unit, onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.meeting_items)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedTextField(item.content.orEmpty(), { v -> onChange { it.copy(content = v) } }, label = { Text(stringResource(R.string.common_content) + " *") }, minLines = 3, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(item.module.orEmpty(), { v -> onChange { it.copy(module = v) } }, label = { Text(stringResource(R.string.meeting_item_module)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(item.note.orEmpty(), { v -> onChange { it.copy(note = v) } }, label = { Text(stringResource(R.string.common_note)) }, minLines = 3, modifier = Modifier.fillMaxWidth())
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Checkbox(item.priority == true, { v -> onChange { it.copy(priority = v) } }); Text(stringResource(R.string.meeting_item_priority))
                }
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.common_done)) } },
        dismissButton = { TextButton(onClick = onDelete) { Text(stringResource(R.string.common_delete), color = K.colors.danger) } },
    )
}

@Composable
private fun ParticipantsBlock(title: String, people: List<MeetingParticipant>, onRemove: (Int) -> Unit, onAdd: () -> Unit) {
    SectionHeader(title, count = people.size)
    FlowRow(Modifier.padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        people.forEachIndexed { i, p ->
            InputChip(
                selected = false, onClick = { onRemove(i) }, label = { Text(p.name.orEmpty()) },
                trailingIcon = { Icon(Icons.Default.Close, stringResource(R.string.common_delete)) },
            )
        }
        AssistChip(onClick = onAdd, label = { Text(stringResource(R.string.meeting_add_person)) }, leadingIcon = { Icon(Solar.Add, null) })
    }
    Spacer(Modifier.width(1.dp))
}
