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
import androidx.compose.runtime.mutableStateListOf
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
import com.kairso.app.R
import com.kairso.app.data.allMembers
import com.kairso.app.data.allProjects
import com.kairso.app.data.api.generated.CreateMeetingMinutesRequest
import com.kairso.app.data.api.generated.MeetingItem
import com.kairso.app.data.api.generated.MeetingItemStatus
import com.kairso.app.data.api.generated.MeetingParticipant
import com.kairso.app.data.api.generated.MeetingSection
import com.kairso.app.data.api.generated.ParticipantKind
import com.kairso.app.data.api.generated.UpdateMeetingMinutesRequest
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.parseDate
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.DateField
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
import java.time.LocalDate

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
    val res = LocalResources.current
    val actions = rememberActions()
    val isNew = meetingId == "new"
    val meeting = rememberQuery(meetingId, topics = setOf(Topic.MEETINGS)) { if (isNew) null else app.api.getMeeting(meetingId) }
    val projects = rememberQuery(ws.id) { app.api.allProjects(ws.id) }

    var title by remember { mutableStateOf("") }
    var date by remember { mutableStateOf<LocalDate?>(LocalDate.now()) }
    var location by remember { mutableStateOf("") }
    var summary by remember { mutableStateOf("") }
    var projectId by remember { mutableStateOf<String?>(null) }
    val attendees = remember { mutableStateListOf<MeetingParticipant>() }
    val recorders = remember { mutableStateListOf<MeetingParticipant>() }
    val items = remember { mutableStateListOf<MeetingItem>() }
    var loaded by remember { mutableStateOf(isNew) }
    var menu by remember { mutableStateOf(false) }
    var exportMenu by remember { mutableStateOf(false) }
    var dialog by remember { mutableStateOf<String?>(null) }
    var editingItem by remember { mutableStateOf<Int?>(null) }

    LaunchedEffect(meeting.data) {
        val m = meeting.data ?: return@LaunchedEffect
        if (loaded && !isNew) return@LaunchedEffect
        title = m.title.orEmpty(); date = parseDate(m.meetingDate); location = m.location.orEmpty(); summary = m.summary.orEmpty()
        projectId = m.projectId
        attendees.clear(); attendees.addAll(m.attendees.orEmpty())
        recorders.clear(); recorders.addAll(m.recorders.orEmpty())
        items.clear(); items.addAll(m.items.orEmpty())
        loaded = true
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
                                exportMenu = false; actions.run { shareBytes(ctx, app.api.exportMeetingPdf(meetingId), "${title.ifBlank { "meeting" }}.pdf", "application/pdf") }
                            })
                            DropdownMenuItem(text = { Text(stringResource(R.string.common_export_excel)) }, onClick = {
                                exportMenu = false
                                actions.run { shareBytes(ctx, app.api.exportMeeting(meetingId), "${title.ifBlank { "meeting" }}.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet") }
                            })
                        }
                        IconButton(onClick = { menu = true }) { Icon(Solar.MenuDots, stringResource(R.string.common_more)) }
                        DropdownMenu(menu, { menu = false }) {
                            val m = meeting.data
                            listOf("preparer" to R.string.sign_preparer, "controller" to R.string.sign_controller).forEach { (role, label) ->
                                val signed = m?.signatures.orEmpty().any { it.role == role && it.userId == ws.me?.id }
                                DropdownMenuItem(text = { Text(stringResource(if (signed) R.string.sign_remove else label)) }, onClick = {
                                    menu = false
                                    actions.run { meeting.set(if (signed) app.api.unsignMeeting(meetingId, role) else app.api.signMeeting(meetingId, role)) }
                                })
                            }
                            DropdownMenuItem(text = { Text(stringResource(R.string.common_delete), color = K.colors.danger) }, onClick = { menu = false; dialog = "delete" })
                        }
                    }
                },
            )
        },
        bottomBar = {
            Row(Modifier.fillMaxWidth().padding(16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            com.kairso.app.ui.components.SecondaryButton(stringResource(R.string.common_cancel), onClick = { nav.back() }, modifier = Modifier.weight(1f))
            PrimaryButton(
                stringResource(if (isNew) R.string.common_create else R.string.common_save), enabled = title.isNotBlank() && loaded, loading = actions.busy,
                modifier = Modifier.weight(1f),
                onClick = {
                    actions.run(successMessage = res.getString(R.string.common_saved)) {
                        val d = date?.toString()
                        if (isNew) {
                            val created = app.api.createMeeting(
                                ws.id,
                                CreateMeetingMinutesRequest(
                                    attendees = attendees.toList(), items = items.toList(), location = location.ifBlank { null }, meetingDate = d,
                                    projectId = projectId, recorders = recorders.toList(), summary = summary.ifBlank { null }, title = title,
                                ),
                            )
                            app.realtime.invalidate(Topic.MEETINGS)
                            nav.back(); nav.meeting(created.id.orEmpty())
                        } else {
                            meeting.set(
                                app.api.updateMeeting(
                                    meetingId,
                                    UpdateMeetingMinutesRequest(
                                        attendees = attendees.toList(), items = items.toList(), location = location, meetingDate = d,
                                        recorders = recorders.toList(), summary = summary, title = title,
                                    ),
                                ),
                            )
                        }
                    }
                },
            )
            }
        },
        containerColor = K.colors.bg,
    ) { pad ->
        if (!loaded) {
            LoadingBox(Modifier.padding(pad))
            return@Scaffold
        }
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
            item {
                KCard(Modifier.padding(16.dp)) {
                    Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(title, { title = it }, label = { Text(stringResource(R.string.common_title)) }, modifier = Modifier.fillMaxWidth())
                        OutlinedTextField(location, { location = it }, label = { Text(stringResource(R.string.meeting_location)) }, modifier = Modifier.fillMaxWidth())
                    }
                    DateField(stringResource(R.string.meeting_date), date, { date = it }, clearable = false)
                    PropertyRow(stringResource(R.string.meeting_project), onClick = if (isNew) ({ dialog = "project" }) else null) {
                        Text(projects.data.orEmpty().firstOrNull { it.id == projectId }?.name ?: "—")
                    }
                }
            }
            item { ParticipantsBlock(stringResource(R.string.meeting_attendees), attendees) { dialog = "attendee" } }
            item { ParticipantsBlock(stringResource(R.string.meeting_recorders), recorders) { dialog = "recorder" } }
            item {
                SectionHeader(stringResource(R.string.meeting_summary))
                OutlinedTextField(summary, { summary = it }, minLines = 3, modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp))
            }
            listOf(MeetingSection.Deployed, MeetingSection.Planned, MeetingSection.Backlog).forEach { section ->
                val inSection = items.withIndex().filter { (it.value.section ?: MeetingSection.Planned) == section }
                item(key = "s" + section.value) {
                    SectionHeader(stringResource(sectionRes(section)), count = inSection.size, action = {
                        TextButton(onClick = { items.add(MeetingItem(section = section, status = MeetingItemStatus.Open)); editingItem = items.lastIndex }) {
                            Text(stringResource(R.string.meeting_add_item))
                        }
                    })
                }
                items(inSection, key = { "i${it.index}" }) { (i, it) ->
                    Row(Modifier.fillMaxWidth().clickable { editingItem = i }.padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(it.status == MeetingItemStatus.Done, onCheckedChange = { on ->
                            items[i] = it.copy(status = if (on) MeetingItemStatus.Done else MeetingItemStatus.Open)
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

    editingItem?.let { idx ->
        val it = items.getOrNull(idx)
        if (it == null) editingItem = null
        else {
            var priority by remember(idx) { mutableStateOf(it.priority == true) }
            FormDialog(
                stringResource(R.string.meeting_items),
                listOf(
                    FormField("content", stringResource(R.string.common_content), it.content.orEmpty(), multiline = true, required = true),
                    FormField("module", stringResource(R.string.meeting_item_module), it.module.orEmpty()),
                    FormField("note", stringResource(R.string.common_note), it.note.orEmpty(), multiline = true),
                ),
                onDismiss = {
                    if (items.getOrNull(idx)?.content.isNullOrBlank()) items.removeAt(idx)
                    editingItem = null
                },
                extra = {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(priority, { priority = it }); Text(stringResource(R.string.meeting_item_priority))
                    }
                    TextButton(onClick = { items.removeAt(idx); editingItem = null }) { Text(stringResource(R.string.common_delete), color = K.colors.danger) }
                },
            ) { v ->
                items[idx] = it.copy(content = v["content"], module = v["module"]?.ifBlank { null }, note = v["note"]?.ifBlank { null }, priority = priority)
            }
        }
    }
    when (dialog) {
        "project" -> OptionsSheet(
            stringResource(R.string.meeting_project),
            listOf(SheetOption<String?>(null, stringResource(R.string.common_none))) + projects.data.orEmpty().map { SheetOption<String?>(it.id, it.name.orEmpty()) },
            selected = projectId, onDismiss = { dialog = null },
        ) { projectId = it }
        "attendee", "recorder" -> {
            val target = if (dialog == "attendee") attendees else recorders
            val members = rememberQuery(ws.id) { app.api.allMembers(ws.id) }
            var typing by remember { mutableStateOf(false) }
            if (typing) TextFieldDialog(stringResource(R.string.meeting_add_person), stringResource(R.string.meeting_person_name), onDismiss = { dialog = null }) {
                target.add(MeetingParticipant(kind = ParticipantKind.Group, name = it))
            } else OptionsSheet(
                stringResource(R.string.meeting_add_person),
                listOf(SheetOption("", stringResource(R.string.meeting_person_name), leading = { Icon(Solar.Add, null) })) +
                    members.data.orEmpty().filter { m -> target.none { it.userId == m.userId } }.map { SheetOption(it.userId.orEmpty(), it.userName.orEmpty()) },
                onDismiss = { if (!typing) dialog = null },
            ) { id ->
                if (id.isEmpty()) typing = true
                else target.add(MeetingParticipant(kind = ParticipantKind.User, name = members.data.orEmpty().firstOrNull { it.userId == id }?.userName, userId = id))
            }
        }
        "delete" -> ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { dialog = null }, onConfirm = {
            actions.run { app.api.deleteMeeting(meetingId); app.realtime.invalidate(Topic.MEETINGS); nav.back() }
        })
    }
}

@Composable
private fun ParticipantsBlock(title: String, people: MutableList<MeetingParticipant>, onAdd: () -> Unit) {
    SectionHeader(title, count = people.size)
    FlowRow(Modifier.padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        people.forEachIndexed { i, p ->
            InputChip(
                selected = false, onClick = { people.removeAt(i) }, label = { Text(p.name.orEmpty()) },
                trailingIcon = { Icon(Icons.Default.Close, stringResource(R.string.common_delete)) },
            )
        }
        AssistChip(onClick = onAdd, label = { Text(stringResource(R.string.meeting_add_person)) }, leadingIcon = { Icon(Solar.Add, null) })
    }
    Spacer(Modifier.width(1.dp))
}
