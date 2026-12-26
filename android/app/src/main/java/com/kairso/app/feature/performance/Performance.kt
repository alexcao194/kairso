package com.kairso.app.feature.performance

import androidx.compose.foundation.layout.WindowInsets
import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.components.KTab
import com.kairso.app.ui.components.KFab
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.filled.Lightbulb
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.allMembers
import com.kairso.app.data.api.generated.BeneficiaryRequest
import com.kairso.app.data.api.generated.CreateFeedbackRequest
import com.kairso.app.data.api.generated.CreateInitiativeRequest
import com.kairso.app.data.api.generated.InitiativeResponse
import com.kairso.app.data.api.generated.InitiativeStatus
import com.kairso.app.data.api.generated.UpdateInitiativeRequest
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.fmtHours
import com.kairso.app.domain.initiativeStatusHue
import com.kairso.app.domain.initiativeStatusRes
import com.kairso.app.domain.parseDecimal
import com.kairso.app.feature.calendar.LateTab
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.ChipRow
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.DateField
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.FormDialog
import com.kairso.app.ui.components.FormField
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.MemberPickerSheet
import com.kairso.app.ui.components.MultiSelectSheet
import com.kairso.app.ui.components.Page
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PropertyRow
import com.kairso.app.ui.components.SheetOption
import com.kairso.app.ui.components.loadMoreItem
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberPaged
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.K
import java.time.LocalDate

@Composable
fun PerformanceScreen(initialTab: String) {
    val nav = LocalNav.current
    var tab by rememberSaveable { mutableStateOf(initialTab) }
    val tabs = listOf("initiatives" to R.string.perf_tab_initiatives, "feedbacks" to R.string.perf_tab_feedbacks, "late" to R.string.perf_tab_late)
    Scaffold(
        topBar = {
            Column {
                KTopBar(stringResource(R.string.perf_title), onBack = { nav.back() })
                PrimaryTabRow(selectedTabIndex = tabs.indexOfFirst { it.first == tab }.coerceAtLeast(0), containerColor = MaterialTheme.colorScheme.background, contentColor = MaterialTheme.colorScheme.onSurface) {
                    tabs.forEach { (k, l) -> KTab(tab == k, onClick = { tab = k }, text = { Text(stringResource(l)) }) }
                }
            }
        },
        containerColor = K.colors.surface,
    ) { pad ->
        Box(Modifier.padding(pad).fillMaxSize()) {
            when (tab) {
                "feedbacks" -> CustomerFeedbackTab()
                "late" -> LateTab()
                else -> InitiativesTab()
            }
        }
    }
}

@Composable
private fun InitiativesTab() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    var status by rememberSaveable { mutableStateOf<String?>(null) }
    var creating by remember { mutableStateOf(false) }
    var open by remember { mutableStateOf<InitiativeResponse?>(null) }
    val list = rememberPaged(ws.id, status, topics = setOf(Topic.PERFORMANCE)) { page ->
        app.api.listInitiatives(ws.id, status = status, limit = 30, page = page).let { Page(it.items.orEmpty(), it.hasMore == true) }
    }
    Scaffold(
        contentWindowInsets = WindowInsets(0),
        floatingActionButton = { KFab(stringResource(R.string.perf_new_initiative)) { creating = true } },
        containerColor = K.colors.surface,
    ) { pad ->
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp)) {
            item {
                ChipRow(listOf<String?>(null) + InitiativeStatus.entries.map { it.value }, status, label = {
                    if (it == null) stringResource(R.string.common_all) else stringResource(initiativeStatusRes(InitiativeStatus(it)))
                }, onSelect = { status = it })
            }
            if (list.items.isEmpty() && !list.loading) item { EmptyState(stringResource(R.string.perf_empty_initiatives), icon = Solar.Lightbulb) }
            items(list.items, key = { it.id.orEmpty() }) { i ->
                ListRow(
                    i.content.orEmpty(), titleMaxLines = 3,
                    subtitle = listOfNotNull(i.proposer?.name, i.estimate?.let { stringResource(R.string.common_hours_short, fmtHours(it)) }, fmtDate(i.createdAt)).joinToString(" · "),
                    leading = { Avatar(i.proposer?.name, url = i.proposer?.avatar, size = 32.dp, profileId = i.proposer?.id) },
                    trailing = { Pill(stringResource(initiativeStatusRes(i.status)), initiativeStatusHue(K.colors, i.status)) },
                    onClick = { open = i },
                )
                KDivider()
            }
            loadMoreItem(list)
        }
    }
    if (creating) {
        var ref by remember { mutableStateOf<Pair<String, String>?>(null) }
        var pickRef by remember { mutableStateOf(false) }
        var earliest by remember { mutableStateOf<LocalDate?>(null) }
        FormDialog(
            stringResource(R.string.perf_new_initiative),
            listOf(
                FormField("content", stringResource(R.string.common_content), multiline = true, required = true),
                FormField("estimate", stringResource(R.string.perf_estimate), keyboard = KeyboardType.Decimal),
            ),
            onDismiss = { creating = false },
            extra = {
                PropertyRow(stringResource(R.string.perf_ref_member), onClick = { pickRef = true }) { Text(ref?.second ?: "—") }
                DateField(stringResource(R.string.perf_earliest_approval), earliest, { earliest = it })
            },
        ) { v ->
            actions.run {
                app.api.createInitiative(
                    ws.id,
                    CreateInitiativeRequest(content = v["content"], estimate = parseDecimal(v["estimate"].orEmpty()), refMemberId = ref?.first, earliestApprovalDate = earliest?.toString()),
                )
                list.refresh()
            }
        }
        if (pickRef) MemberPickerSheet(stringResource(R.string.perf_ref_member), onDismiss = { pickRef = false }) { id, name -> ref = id to name }
    }
    open?.let { i -> InitiativeSheet(i, onDismiss = { open = null }) { list.refresh() } }
}

@Composable
private fun InitiativeSheet(i: InitiativeResponse, onDismiss: () -> Unit, onChanged: () -> Unit) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    var editing by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf(false) }
    val canManage = ws.isAdmin || ws.can("performance.manage")
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 16.dp)) {
            Text(i.content.orEmpty(), style = MaterialTheme.typography.bodyLarge, modifier = Modifier.padding(16.dp))
            ListRow(stringResource(R.string.common_status), trailing = { Pill(stringResource(initiativeStatusRes(i.status)), initiativeStatusHue(K.colors, i.status)) })
            ListRow(stringResource(R.string.perf_estimate), subtitle = i.estimate?.let { fmtHours(it) } ?: "—")
            ListRow(stringResource(R.string.perf_ref_member), subtitle = i.refMember?.name ?: "—")
            if (!i.changesAfter.isNullOrBlank()) ListRow(stringResource(R.string.perf_changes_after), subtitle = i.changesAfter)
            if (canManage) InitiativeStatus.entries.filter { it != i.status }.forEach { s ->
                ListRow(stringResource(initiativeStatusRes(s)), leading = { Pill(stringResource(R.string.common_status), initiativeStatusHue(K.colors, s)) }, onClick = {
                    actions.run { app.api.updateInitiative(i.id.orEmpty(), UpdateInitiativeRequest(status = s)); onChanged(); onDismiss() }
                })
            }
            ListRow(stringResource(R.string.common_edit), onClick = { editing = true })
            ListRow(stringResource(R.string.common_delete), onClick = { deleting = true })
        }
    }
    if (editing) FormDialog(
        stringResource(R.string.common_edit),
        listOf(
            FormField("content", stringResource(R.string.common_content), i.content.orEmpty(), multiline = true, required = true),
            FormField("estimate", stringResource(R.string.perf_estimate), i.estimate?.let { fmtHours(it) }.orEmpty(), keyboard = KeyboardType.Decimal),
            FormField("changes", stringResource(R.string.perf_changes_after), i.changesAfter.orEmpty(), multiline = true),
        ),
        onDismiss = { editing = false },
    ) { v ->
        actions.run {
            app.api.updateInitiative(i.id.orEmpty(), UpdateInitiativeRequest(content = v["content"], estimate = parseDecimal(v["estimate"].orEmpty()), changesAfter = v["changes"]))
            onChanged(); onDismiss()
        }
    }
    if (deleting) ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { deleting = false }, onConfirm = {
        actions.run { app.api.deleteInitiative(i.id.orEmpty()); onChanged(); onDismiss() }
    })
}

@Composable
private fun CustomerFeedbackTab() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    var creating by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf<String?>(null) }
    val list = rememberPaged(ws.id, topics = setOf(Topic.PERFORMANCE)) { page ->
        app.api.listCustomerFeedbacks(ws.id, limit = 30, page = page).let { Page(it.items.orEmpty(), it.hasMore == true) }
    }
    val canManage = ws.isAdmin || ws.can("performance.manage")
    Scaffold(
        contentWindowInsets = WindowInsets(0),
        floatingActionButton = {
            if (canManage) KFab(stringResource(R.string.perf_new_feedback)) { creating = true }
        },
        containerColor = K.colors.surface,
    ) { pad ->
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp)) {
            if (list.items.isEmpty() && !list.loading) item { EmptyState(stringResource(R.string.perf_empty_feedbacks)) }
            items(list.items, key = { it.id.orEmpty() }) { f ->
                ListRow(
                    f.content.orEmpty(), titleMaxLines = 3,
                    subtitle = listOfNotNull(
                        f.feedbackText?.let { "“$it”" },
                        f.beneficiaries.orEmpty().joinToString(", ") { it.name.orEmpty() }.ifBlank { null },
                        f.estimate?.let { stringResource(R.string.common_hours_short, fmtHours(it)) },
                        fmtDate(f.createdAt),
                    ).joinToString(" · "),
                    onClick = if (canManage) ({ deleting = f.id }) else null,
                )
                KDivider()
            }
            loadMoreItem(list)
        }
    }
    if (creating) {
        val members = rememberQuery(ws.id) { app.api.allMembers(ws.id) }
        var chosen by remember { mutableStateOf(setOf<String>()) }
        var picking by remember { mutableStateOf(false) }
        FormDialog(
            stringResource(R.string.perf_new_feedback),
            listOf(
                FormField("content", stringResource(R.string.common_content), multiline = true, required = true),
                FormField("text", stringResource(R.string.perf_feedback_text), multiline = true),
                FormField("estimate", stringResource(R.string.perf_estimate), keyboard = KeyboardType.Decimal),
            ),
            onDismiss = { creating = false },
            extra = {
                PropertyRow(stringResource(R.string.perf_beneficiaries), onClick = { picking = true }) {
                    Text(members.data.orEmpty().filter { it.userId in chosen }.joinToString(", ") { it.userName.orEmpty() }.ifBlank { "—" })
                }
            },
        ) { v ->
            actions.run {
                app.api.createCustomerFeedback(
                    ws.id,
                    CreateFeedbackRequest(
                        beneficiaries = chosen.map { BeneficiaryRequest(userId = it, weight = 1.0) },
                        content = v["content"], estimate = parseDecimal(v["estimate"].orEmpty()), feedbackText = v["text"]?.ifBlank { null },
                    ),
                )
                list.refresh()
            }
        }
        if (picking) MultiSelectSheet(
            stringResource(R.string.perf_beneficiaries),
            members.data.orEmpty().map { SheetOption(it.userId.orEmpty(), it.userName.orEmpty(), leading = { Avatar(it.userName, url = it.userAvatar, size = 30.dp) }) },
            initial = chosen, onDismiss = { picking = false },
        ) { chosen = it }
    }
    deleting?.let { id ->
        ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { deleting = null }, onConfirm = {
            actions.run { app.api.deleteCustomerFeedback(id); list.refresh() }
        })
    }
}
