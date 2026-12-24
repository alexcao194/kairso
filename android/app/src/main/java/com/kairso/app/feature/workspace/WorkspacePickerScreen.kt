package com.kairso.app.feature.workspace

import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.components.KFab
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Checkbox
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.api.generated.CreateWorkspaceRequest
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.roleRes
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.FormDialog
import com.kairso.app.ui.components.FormField
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalSnackbar
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.theme.K

/**
 * Lists the user's workspaces and pending invitations. Used after sign-in and
 * from the workspace menu ([onPicked] lets the caller close itself).
 */
@Composable
fun WorkspacePickerScreen(currentId: String? = null, onBack: (() -> Unit)? = null, onPicked: () -> Unit = {}) {
    val app = LocalApp.current
    val actions = rememberActions()
    val workspaces = rememberQuery(topics = setOf(Topic.WORKSPACES)) { app.api.listWorkspaces(limit = 100).items.orEmpty() }
    val invitations = rememberQuery(topics = setOf(Topic.WORKSPACES, Topic.NOTIFICATIONS)) {
        app.api.listMyWorkspaceInvitations(limit = 50).items.orEmpty().filter { it.status == null || it.status == "pending" }
    }
    var creating by remember { mutableStateOf(false) }

    fun pick(id: String) {
        app.session.setWorkspace(id)
        onPicked()
    }

    Scaffold(
        topBar = {
            KTopBar(
                stringResource(R.string.ws_choose), onBack = onBack,
                actions = {
                    if (onBack == null) IconButton(onClick = { app.auth.signOut() }) {
                        Icon(Solar.Logout, stringResource(R.string.nav_sign_out))
                    }
                },
            )
        },
        floatingActionButton = {
            KFab(stringResource(R.string.ws_create)) { creating = true }
        },
        snackbarHost = { SnackbarHost(LocalSnackbar.current) },
        containerColor = K.colors.bg,
    ) { pad ->
        LazyColumn(Modifier.fillMaxSize().padding(pad), contentPadding = PaddingValues(bottom = 96.dp)) {
            item {
                Text(stringResource(R.string.ws_choose_hint), color = K.colors.inkMuted, modifier = Modifier.padding(16.dp))
            }
            val inv = invitations.data.orEmpty()
            if (inv.isNotEmpty()) {
                item { SectionHeader(stringResource(R.string.ws_invitations), count = inv.size) }
                items(inv, key = { "inv" + it.id }) { i ->
                    KCard(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                        ListRow(
                            i.workspaceName.orEmpty(),
                            subtitle = stringResource(R.string.ws_invited_by, i.inviterName ?: i.inviterAlias.orEmpty(), stringResource(roleRes(i.role?.value))),
                            leading = { Avatar(i.workspaceName, url = null, size = 36.dp) },
                        )
                        Row(Modifier.padding(start = 12.dp, bottom = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            TextButton(onClick = {
                                actions.run {
                                    app.api.acceptWorkspaceInvitation(i.workspaceId.orEmpty(), i.id.orEmpty())
                                    invitations.refresh(); workspaces.refresh()
                                }
                            }) { Text(stringResource(R.string.ws_accept)) }
                            TextButton(onClick = {
                                actions.run { app.api.rejectWorkspaceInvitation(i.workspaceId.orEmpty(), i.id.orEmpty()); invitations.refresh() }
                            }) { Text(stringResource(R.string.ws_decline), color = K.colors.danger) }
                        }
                    }
                }
            }
            item { SectionHeader(stringResource(R.string.nav_section_workspace)) }
            item {
                QueryContent(workspaces) { list ->
                    if (list.isEmpty()) EmptyState(stringResource(R.string.ws_none))
                    else KCard(Modifier.padding(horizontal = 16.dp)) {
                        list.forEachIndexed { idx, w ->
                            if (idx > 0) KDivider(start = 64.dp)
                            ListRow(
                                w.name.orEmpty(),
                                leading = { Avatar(w.name, url = w.avatar, size = 36.dp, seed = w.id) },
                                trailing = { if (w.id == currentId) Icon(Icons.Default.Check, null, tint = K.colors.accent) },
                                onClick = { pick(w.id.orEmpty()) },
                            )
                        }
                    }
                }
            }
        }
    }

    if (creating) {
        var withSample by remember { mutableStateOf(true) }
        FormDialog(
            stringResource(R.string.ws_create),
            listOf(FormField("name", stringResource(R.string.ws_create_hint), required = true)),
            onDismiss = { creating = false },
            confirmLabel = stringResource(R.string.common_create),
            extra = {
                Row(
                    Modifier.fillMaxWidth().toggleable(withSample, role = Role.Checkbox, onValueChange = { withSample = it }).padding(vertical = 4.dp),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Checkbox(withSample, onCheckedChange = null)
                    Column {
                        Text(stringResource(R.string.ws_create_sample))
                        Text(stringResource(R.string.ws_create_sample_hint), style = MaterialTheme.typography.bodySmall, color = K.colors.inkMuted)
                    }
                }
            },
        ) { v ->
            actions.run {
                val ws = app.api.createWorkspace(CreateWorkspaceRequest(name = v["name"], withSampleData = withSample))
                pick(ws.id.orEmpty())
            }
        }
    }
}
