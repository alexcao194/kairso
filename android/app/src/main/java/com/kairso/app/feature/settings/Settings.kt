package com.kairso.app.feature.settings

import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.components.KFab
import androidx.compose.ui.res.pluralStringResource
import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Key
import androidx.compose.material.icons.filled.Palette
import androidx.compose.material3.Checkbox
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.material3.OutlinedSecureTextField
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import com.kairso.app.BuildConfig
import com.kairso.app.R
import com.kairso.app.data.api.ApiException
import com.kairso.app.data.api.generated.SetMemberRolesRequest
import com.kairso.app.feature.org.RoleChips
import com.kairso.app.feature.org.hueNamed
import com.kairso.app.feature.org.rolesByMember
import com.kairso.app.ui.components.MultiSelectSheet
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.size
import androidx.compose.ui.draw.clip
import com.kairso.app.data.allMembers
import com.kairso.app.data.api.generated.CreateAPIKeyRequest
import com.kairso.app.data.api.generated.CreateWorkspaceLinkRequest
import com.kairso.app.data.api.generated.CreateWorkspaceNoteRequest
import com.kairso.app.data.api.generated.CreateWorkspaceFileRequest
import com.kairso.app.data.api.generated.InviteMemberRequest
import com.kairso.app.data.api.generated.QuoteSettingsRequest
import com.kairso.app.data.api.generated.UpdateMeRequest
import com.kairso.app.data.api.generated.UpdateMemberRoleRequest
import com.kairso.app.data.api.generated.UpdateRolePermissionsRequest
import com.kairso.app.data.api.generated.UpdateWorkspaceNoteRequest
import com.kairso.app.data.api.generated.UpdateWorkspaceRequest
import com.kairso.app.data.api.generated.UpsertAttendanceSettingRequest
import com.kairso.app.data.api.generated.UpsertFileSettingsRequest
import com.kairso.app.data.api.generated.UpsertKPISettingsRequest
import com.kairso.app.data.api.generated.WebhookRequest
import com.kairso.app.data.api.generated.WebhookResponse
import com.kairso.app.data.api.generated.WorkspaceRole
import com.kairso.app.data.attendanceCheckBody
import com.kairso.app.data.readPicked
import com.kairso.app.data.realtime.Topic
import com.kairso.app.data.upload
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.fmtNumber
import com.kairso.app.domain.formatBytes
import com.kairso.app.domain.parseDecimal
import com.kairso.app.domain.relativeTime
import com.kairso.app.domain.roleRank
import com.kairso.app.domain.roleRes
import com.kairso.app.feature.calendar.WorkWeekEditor
import com.kairso.app.feature.projects.Resource
import com.kairso.app.feature.projects.ResourceSource
import com.kairso.app.feature.projects.ResourcesPane
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.FormDialog
import com.kairso.app.ui.components.FormField
import com.kairso.app.ui.components.IconTile
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.LabelChip
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.OptionsSheet
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PrimaryButton
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.data.allProjects
import com.kairso.app.ui.components.SheetOption
import com.kairso.app.ui.components.SwitchRow
import com.kairso.app.ui.components.copyText
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.Hue
import com.kairso.app.ui.theme.K
import com.kairso.app.ui.theme.KColors

private data class Section(val key: String, val label: Int, val icon: ImageVector, val hue: (KColors) -> Hue, val adminOnly: Boolean = false)

private val GROUPS = listOf(
    R.string.settings_group_you to listOf(
        Section("profile", R.string.settings_profile, Solar.User, { it.blue }),
        Section("appearance", R.string.settings_appearance, Solar.Palette, { it.violet }),
        Section("notifications", R.string.settings_notifications, Solar.Bell, { it.rose }),
        Section("api-keys", R.string.settings_api_keys, Solar.Key, { it.amber }),
    ),
    R.string.settings_group_workspace to listOf(
        Section("workspace", R.string.settings_workspace_general, Solar.Tuning, { it.blue }, adminOnly = true),
        Section("members", R.string.settings_members, Solar.UsersGroup, { it.green }),
        Section("permissions", R.string.settings_permissions, Solar.Shield, { it.violet }, adminOnly = true),
        Section("resources", R.string.nav_resources, Solar.Server, { it.cyan }),
        Section("labels", R.string.settings_labels, Solar.Tag, { it.pink }),
    ),
    R.string.settings_group_operations to listOf(
        Section("attendance", R.string.settings_attendance, Solar.Calendar, { it.teal }, adminOnly = true),
        Section("kpi", R.string.settings_kpi, Solar.Speedometer, { it.orange }, adminOnly = true),
        Section("files", R.string.settings_files, Solar.Folder, { it.cyan }, adminOnly = true),
        Section("quotes", R.string.settings_quotes, Solar.Bill, { it.green }, adminOnly = true),
    ),
    R.string.settings_group_system to listOf(
        Section("webhooks", R.string.settings_webhooks, Solar.Routing, { it.violet }, adminOnly = true),
        Section("audit", R.string.settings_audit, Solar.History, { it.blue }),
        Section("about", R.string.settings_about, Solar.Info, { it.teal }),
    ),
)

private fun sectionTitle(key: String) = GROUPS.flatMap { it.second }.firstOrNull { it.key == key }?.label ?: R.string.settings_title

@Composable
fun SettingsScreen() {
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    Scaffold(topBar = { KTopBar(stringResource(R.string.settings_title), onBack = { nav.back() }) }, containerColor = K.colors.bg) { pad ->
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
            item {
                KCard(Modifier.padding(16.dp)) {
                    ListRow(ws.me?.name.orEmpty(), subtitle = ws.me?.email, leading = { Avatar(ws.me?.name, url = ws.me?.avatar, size = 44.dp) }, onClick = { nav.profile() })
                }
            }
            GROUPS.forEach { (title, sections) ->
                val visible = sections.filter { (!it.adminOnly || ws.isAdmin) && (it.key != "kpi" || ws.kpiOn) }
                if (visible.isEmpty()) return@forEach
                item { SectionHeader(stringResource(title)) }
                item {
                    KCard(Modifier.padding(horizontal = 16.dp)) {
                        visible.forEachIndexed { i, s ->
                            if (i > 0) KDivider(start = 56.dp)
                            ListRow(stringResource(s.label), leading = { IconTile(s.icon, s.hue(K.colors), 30.dp) }, onClick = { if (s.key == "profile") nav.profile() else nav.settings(s.key) })
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun SettingsSectionScreen(section: String) {
    val nav = LocalNav.current
    Scaffold(topBar = { KTopBar(stringResource(if (section == "profile") R.string.profile_info else sectionTitle(section)), onBack = { nav.back() }) }, containerColor = K.colors.bg) { pad ->
        Box(Modifier.padding(pad).fillMaxSize()) {
            when (section) {
                "profile" -> ProfileSection()
                "appearance" -> AppearanceSection()
                "notifications" -> NotificationsSection()
                "api-keys" -> ApiKeysSection()
                "workspace" -> WorkspaceSection()
                "members" -> MembersSection()
                "permissions" -> PermissionsSection()
                "resources" -> WorkspaceResources()
                "labels" -> LabelsSection()
                "attendance" -> AttendanceSettingsSection()
                "kpi" -> KpiSettingsSection()
                "files" -> FileSettingsSection()
                "quotes" -> QuoteSettingsSection()
                "webhooks" -> WebhooksSection()
                "audit" -> AuditSection()
                else -> AboutSection()
            }
        }
    }
}

// ---- You ---------------------------------------------------------------------------

@Composable
private fun ProfileSection() {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val res = LocalResources.current
    val actions = rememberActions()
    val me = rememberQuery(topics = setOf(Topic.ME)) { app.api.getCurrentUser() }
    val fields = remember { mutableStateMapOf<String, String>() }
    LaunchedEffect(me.data) {
        me.data?.let { u ->
            fields["name"] = u.name.orEmpty(); fields["alias"] = u.alias.orEmpty(); fields["nickname"] = u.nickname.orEmpty()
            fields["phone"] = u.phone.orEmpty(); fields["birthday"] = u.birthday.orEmpty().take(10); fields["bio"] = u.bio.orEmpty()
        }
    }
    val avatarPicker = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) actions.run {
            val f = app.upload(readPicked(ctx, uri), "user")
            me.set(app.api.updateCurrentUser(UpdateMeRequest(avatar = f.fileUrl)))
            app.realtime.invalidate(Topic.ME)
        }
    }
    QueryContent(me) { u ->
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp)) {
            item {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Avatar(u.name, url = u.avatar, size = 64.dp)
                    TextButton(onClick = { avatarPicker.launch("image/*") }) { Text(stringResource(R.string.profile_change_avatar)) }
                }
                Text(u.email.orEmpty(), color = K.colors.inkFaint, modifier = Modifier.padding(vertical = 8.dp))
            }
            listOf(
                "name" to R.string.profile_name, "alias" to R.string.profile_alias, "nickname" to R.string.profile_nickname,
                "phone" to R.string.profile_phone, "birthday" to R.string.profile_birthday, "bio" to R.string.profile_bio,
            ).forEach { (k, label) ->
                item {
                    OutlinedTextField(
                        fields[k].orEmpty(), { fields[k] = it }, label = { Text(stringResource(label)) },
                        placeholder = if (k == "birthday") ({ Text("YYYY-MM-DD") }) else null,
                        minLines = if (k == "bio") 3 else 1, modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp),
                    )
                }
            }
            item {
                PrimaryButton(stringResource(R.string.common_save), loading = actions.busy, modifier = Modifier.fillMaxWidth().padding(top = 12.dp), onClick = {
                    actions.run(successMessage = res.getString(R.string.common_saved)) {
                        me.set(
                            app.api.updateCurrentUser(
                                UpdateMeRequest(
                                    alias = fields["alias"], bio = fields["bio"], birthday = fields["birthday"]?.ifBlank { null }, locale = null,
                                    name = fields["name"], nickname = fields["nickname"], phone = fields["phone"],
                                ),
                            ),
                        )
                        app.realtime.invalidate(Topic.ME)
                    }
                })
            }
            item { PasswordCard() }
        }
    }
}

/** Change the Kairso password, or add one to an account that signs in with Google or Apple. */
@Composable
private fun PasswordCard() {
    val app = LocalApp.current
    val res = LocalResources.current
    val actions = rememberActions()
    val account = rememberQuery(topics = setOf(Topic.ME)) { app.api.getSignInAccount() }
    val has = account.data?.hasPassword ?: return
    var open by remember { mutableStateOf(false) }
    val current = rememberTextFieldState()
    val next = rememberTextFieldState()
    val again = rememberTextFieldState()
    var error by remember { mutableStateOf<String?>(null) }

    Column(Modifier.padding(top = 24.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (!open) {
            TextButton(onClick = { open = true }) { Text(stringResource(if (has) R.string.password_change else R.string.password_add)) }
            return@Column
        }
        if (has) OutlinedSecureTextField(current, label = { Text(stringResource(R.string.password_current)) }, modifier = Modifier.fillMaxWidth())
        OutlinedSecureTextField(next, label = { Text(stringResource(R.string.password_new)) }, modifier = Modifier.fillMaxWidth())
        OutlinedSecureTextField(again, label = { Text(stringResource(R.string.login_confirm_password)) }, modifier = Modifier.fillMaxWidth())
        Text(error ?: stringResource(R.string.password_note), color = if (error != null) MaterialTheme.colorScheme.error else K.colors.inkMuted)
        PrimaryButton(stringResource(if (has) R.string.password_change else R.string.password_add), loading = actions.busy, modifier = Modifier.fillMaxWidth(), onClick = {
            val pw = next.text.toString()
            error = when {
                pw.length < 8 -> res.getString(R.string.login_pw_too_short)
                pw != again.text.toString() -> res.getString(R.string.login_pw_mismatch)
                else -> null
            }
            if (error == null) actions.run(successMessage = res.getString(R.string.password_saved)) {
                app.auth.changePassword(current.text.toString(), pw)
                listOf(current, next, again).forEach { it.clearText() }
                open = false
                app.realtime.invalidate(Topic.ME)
            }
        })
        TextButton(onClick = { open = false; error = null }) { Text(stringResource(R.string.common_cancel)) }
    }
}

@Composable
private fun AppearanceSection() {
    val app = LocalApp.current
    val session by app.session.state.collectAsState()
    Column(Modifier.padding(16.dp)) {
        KCard {
            listOf("system" to R.string.settings_theme_system, "light" to R.string.settings_theme_light, "dark" to R.string.settings_theme_dark).forEach { (mode, label) ->
                ListRow(stringResource(label), trailing = { Checkbox(session.themeMode == mode, { app.session.setThemeMode(mode) }) }, onClick = { app.session.setThemeMode(mode) })
            }
        }
        SectionHeader(stringResource(R.string.settings_language))
        Text(stringResource(R.string.settings_language_hint), color = K.colors.inkMuted, modifier = Modifier.padding(horizontal = 16.dp))
    }
}

@Composable
private fun NotificationsSection() {
    val app = LocalApp.current
    val ctx = LocalContext.current
    var granted by remember {
        mutableStateOf(Build.VERSION.SDK_INT < 33 || ContextCompat.checkSelfPermission(ctx, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED)
    }
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted = it; if (it) app.push.register() }
    Column(Modifier.padding(16.dp)) {
        KCard {
            ListRow(
                stringResource(if (granted && app.push.isAvailable) R.string.settings_push_on else R.string.settings_push_off),
                titleMaxLines = 3,
                onClick = { if (!granted && Build.VERSION.SDK_INT >= 33) launcher.launch(Manifest.permission.POST_NOTIFICATIONS) },
            )
        }
    }
}

@Composable
private fun ApiKeysSection() {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    val keys = rememberQuery { app.api.listMyApiKeys() }
    var creating by remember { mutableStateOf(false) }
    var created by remember { mutableStateOf<String?>(null) }
    var revoking by remember { mutableStateOf<String?>(null) }
    // Nested in the section screen's Scaffold: no window insets again (that left a big gap on top).
    Scaffold(
        contentWindowInsets = WindowInsets(0),
        floatingActionButton = { KFab(stringResource(R.string.apikey_new)) { creating = true } },
        containerColor = K.colors.bg,
    ) { pad ->
        QueryContent(keys, Modifier.padding(pad)) { list ->
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp)) {
                created?.let { key ->
                    item {
                        KCard(Modifier.padding(16.dp)) {
                            ListRow(key, subtitle = stringResource(R.string.apikey_created), titleMaxLines = 3, trailing = { Icon(Solar.Copy, null) }, onClick = { copyText(ctx, key) })
                        }
                    }
                }
                if (list.isEmpty()) item { EmptyState(stringResource(R.string.apikey_empty)) }
                items(list, key = { it.id.orEmpty() }) { k ->
                    ListRow(
                        k.name.orEmpty(),
                        subtitle = listOfNotNull(
                            "${k.prefix.orEmpty()}…",
                            k.lastUsedAt?.let { stringResource(R.string.apikey_last_used, relativeTime(it)) } ?: stringResource(R.string.apikey_never_used),
                            k.expiresAt?.let { "→ " + fmtDate(it) },
                        ).joinToString(" · "),
                        trailing = { TextButton(onClick = { revoking = k.id }) { Text(stringResource(R.string.apikey_revoke), color = K.colors.danger) } },
                    )
                    KDivider()
                }
            }
        }
    }
    if (creating) FormDialog(
        stringResource(R.string.apikey_new),
        listOf(FormField("name", stringResource(R.string.common_name), required = true), FormField("days", stringResource(R.string.apikey_expires_days), keyboard = KeyboardType.Number)),
        onDismiss = { creating = false },
    ) { v ->
        actions.run {
            created = app.api.createApiKey(CreateAPIKeyRequest(expiresInDays = v["days"]?.toIntOrNull(), name = v["name"])).key
            keys.refresh()
        }
    }
    revoking?.let { id ->
        ConfirmDialog(stringResource(R.string.apikey_revoke_confirm), confirmLabel = stringResource(R.string.apikey_revoke), onDismiss = { revoking = null }, onConfirm = {
            actions.run { app.api.revokeApiKey(id); keys.refresh() }
        })
    }
}

// ---- Workspace ----------------------------------------------------------------------

private val BRAND_COLORS = listOf("#4F46E5", "#2563EB", "#7C3AED", "#DB2777", "#E11D48", "#EA580C", "#D97706", "#059669", "#0D9488", "#0891B2")

@Composable
private fun WorkspaceSection() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val ctx = LocalContext.current
    val res = LocalResources.current
    val actions = rememberActions()
    var name by remember { mutableStateOf(ws.workspace?.name.orEmpty()) }
    var color by remember { mutableStateOf(ws.workspace?.brandColor) }
    var deleting by remember { mutableStateOf(false) }
    val avatarPicker = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) actions.run {
            val f = app.upload(readPicked(ctx, uri), "workspace_file", ws.id)
            app.api.updateWorkspace(ws.id, UpdateWorkspaceRequest(avatar = f.fileUrl))
            app.realtime.invalidate(Topic.WORKSPACES)
        }
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp)) {
        item {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Avatar(ws.workspace?.name, url = ws.workspace?.avatar, size = 56.dp, seed = ws.id)
                TextButton(onClick = { avatarPicker.launch("image/*") }) { Text(stringResource(R.string.profile_change_avatar)) }
            }
            OutlinedTextField(name, { name = it }, label = { Text(stringResource(R.string.settings_workspace_name)) }, modifier = Modifier.fillMaxWidth().padding(vertical = 8.dp))
            Text(stringResource(R.string.settings_brand_color), style = MaterialTheme.typography.labelMedium, color = K.colors.inkFaint)
            // Real swatches: label-less chips showed as empty boxes and only the hex code was visible.
            com.kairso.app.ui.components.ColorSwatches(BRAND_COLORS + listOfNotNull(color?.takeIf { c -> BRAND_COLORS.none { it.equals(c, true) } }), color, Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) { color = it }
            LabelChip(color ?: "—", color)
            PrimaryButton(stringResource(R.string.common_save), loading = actions.busy, modifier = Modifier.fillMaxWidth().padding(top = 16.dp), onClick = {
                actions.run(successMessage = res.getString(R.string.common_saved)) {
                    app.api.updateWorkspace(ws.id, UpdateWorkspaceRequest(name = name, brandColor = color))
                    app.realtime.invalidate(Topic.WORKSPACES)
                }
            })
        }
        if (ws.can("workspace.settings")) item {
            fun save(body: UpdateWorkspaceRequest) {
                if (!actions.busy) actions.run(successMessage = res.getString(R.string.common_saved)) {
                    app.api.updateWorkspace(ws.id, body)
                    app.realtime.invalidate(Topic.WORKSPACES)
                }
            }
            SectionHeader(stringResource(R.string.settings_features))
            KCard {
                SwitchRow(stringResource(R.string.settings_kpi), ws.kpiOn, onChange = { save(UpdateWorkspaceRequest(kpiEnabled = it)) })
                KDivider()
                SwitchRow(stringResource(R.string.payroll_title), ws.payrollOn, onChange = { save(UpdateWorkspaceRequest(payrollEnabled = it)) }, subtitle = stringResource(R.string.settings_payroll_needs_kpi))
            }
        }
        if (ws.isHolder) item {
            SectionHeader(stringResource(R.string.settings_workspace_delete))
            KCard { ListRow(stringResource(R.string.settings_workspace_delete), leading = { Icon(Solar.Trash, null, tint = K.colors.danger) }, onClick = { deleting = true }) }
        }
    }
    if (deleting) ConfirmDialog(stringResource(R.string.settings_workspace_delete_confirm), onDismiss = { deleting = false }, onConfirm = {
        actions.run { app.api.deleteWorkspace(ws.id); app.session.setWorkspace(null) }
    })
}

@Composable
private fun MembersSection() {
    val app = LocalApp.current
    val nav = LocalNav.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    val res = LocalResources.current
    val members = rememberQuery(ws.id, topics = setOf(Topic.MEMBERS)) { app.api.allMembers(ws.id) }
    val customRoles = rememberQuery(ws.id, topics = setOf(Topic.ROLES, Topic.MEMBERS)) { app.api.listCustomRoles(ws.id) }
    val held = rolesByMember(customRoles.data)
    var inviting by remember { mutableStateOf(false) }
    var target by remember { mutableStateOf<com.kairso.app.data.api.generated.WorkspaceMemberResponse?>(null) }
    var removing by remember { mutableStateOf<com.kairso.app.data.api.generated.WorkspaceMemberResponse?>(null) }
    var assigning by remember { mutableStateOf<com.kairso.app.data.api.generated.WorkspaceMemberResponse?>(null) }
    val canManage = ws.isAdmin || ws.can("members.manage")
    // Built-in role and removal: not yourself, nobody above you. Custom roles (as on the web): anyone
    // but the holder, unless you are the holder; the server refuses roles with permissions you lack.
    fun canEditBuiltin(m: com.kairso.app.data.api.generated.WorkspaceMemberResponse) =
        canManage && m.userId != ws.me?.id && roleRank(ws.role) >= roleRank(m.role?.value)
    fun canAssignCustom(m: com.kairso.app.data.api.generated.WorkspaceMemberResponse) =
        canManage && m.status?.value != "pending" && !m.userId.isNullOrEmpty() && (m.role?.value != "holder" || ws.isHolder) && customRoles.data.orEmpty().isNotEmpty()
    // Nested in the section screen's Scaffold: no window insets again (that left a big gap on top).
    Scaffold(
        contentWindowInsets = WindowInsets(0),
        floatingActionButton = {
            if (canManage) KFab(stringResource(R.string.settings_invite)) { inviting = true }
        },
        containerColor = K.colors.surface,
    ) { pad ->
        QueryContent(members, Modifier.padding(pad)) { list ->
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp)) {
                items(list, key = { it.userId ?: it.invitationId.orEmpty() }) { m ->
                    val pending = m.status?.value == "pending"
                    val roles = held[m.userId].orEmpty()
                    ListRow(
                        m.userName ?: m.userAlias.orEmpty(),
                        subtitle = listOfNotNull(m.userAlias?.let { "@$it" }, if (pending) stringResource(R.string.settings_invite_pending) else null).joinToString(" · "),
                        leading = { Avatar(m.userName, url = m.userAvatar, size = 36.dp, profileId = if (pending) null else m.userId) },
                        trailing = { Pill(stringResource(roleRes(m.role?.value)), if (m.role?.value == "holder") K.colors.violet else if (m.role?.value == "admin") K.colors.blue else K.colors.green) },
                        below = if (roles.isNotEmpty()) ({ RoleChips(roles, max = 3) }) else null,
                        onClick = if (canEditBuiltin(m) || canAssignCustom(m)) ({ target = m }) else if (!pending && m.userId != null) ({ nav.profile(m.userId) }) else null,
                    )
                    KDivider(start = 64.dp)
                }
            }
        }
    }
    if (inviting) {
        var role by remember { mutableStateOf(WorkspaceRole.Member) }
        FormDialog(
            stringResource(R.string.settings_invite),
            listOf(FormField("alias", stringResource(R.string.settings_invite_alias), required = true)),
            onDismiss = { inviting = false },
            extra = {
                com.kairso.app.ui.components.ChipRow(listOf(WorkspaceRole.Member, WorkspaceRole.Admin), role, label = { stringResource(roleRes(it.value)) }, onSelect = { role = it })
            },
        ) { v ->
            actions.run { app.api.inviteMemberToWorkspace(ws.id, InviteMemberRequest(role = role, userAlias = v["alias"]?.removePrefix("@"))); members.refresh() }
        }
    }
    target?.let { m ->
        val pending = m.status?.value == "pending"
        val builtin = canEditBuiltin(m)
        val options = buildList {
            if (canAssignCustom(m)) add(SheetOption("custom", stringResource(R.string.org_assign_roles), subtitle = held[m.userId].orEmpty().joinToString(", ") { it.name.orEmpty() }.ifEmpty { null }))
            if (builtin && !pending) listOf(WorkspaceRole.Member, WorkspaceRole.Admin).forEach { add(SheetOption("role:${it.value}", stringResource(roleRes(it.value)))) }
            if (builtin) add(SheetOption("remove", stringResource(if (pending) R.string.settings_cancel_invite else R.string.settings_remove_member)))
        }
        OptionsSheet(m.userName ?: m.userAlias.orEmpty(), options, selected = m.role?.value?.let { "role:$it" }, onDismiss = { target = null }) { choice ->
            when {
                choice == "custom" -> assigning = m
                choice == "remove" -> if (pending) actions.run { app.api.cancelWorkspaceInvitation(ws.id, m.invitationId.orEmpty()); members.refresh() } else removing = m
                else -> actions.run { app.api.updateMemberRoleInWorkspace(ws.id, m.userId.orEmpty(), UpdateMemberRoleRequest(role = WorkspaceRole(choice.removePrefix("role:")))); members.refresh() }
            }
        }
    }
    assigning?.let { m ->
        val all = customRoles.data.orEmpty().sortedBy { it.position ?: 0 }
        val before = held[m.userId].orEmpty().mapNotNull { it.id }.toSet()
        MultiSelectSheet(
            stringResource(R.string.org_roles_of, m.userName ?: m.userAlias.orEmpty()),
            all.map { r -> SheetOption(r.id.orEmpty(), r.name.orEmpty(), leading = { RoleChipDot(r.color) }, subtitle = r.description?.takeIf { it.isNotBlank() }) },
            initial = before,
            onDismiss = { assigning = null },
        ) { chosen ->
            if (chosen == before) return@MultiSelectSheet
            // Anti-escalation (403 ForbiddenRole): name the first changed role with a permission the caller lacks.
            val forbidden = { e: Throwable ->
                if (e is ApiException && e.status == 403) {
                    val changed = all.filter { it.id in (chosen - before) + (before - chosen) }
                    val culprit = changed.firstOrNull { r -> !ws.isHolder && r.permissions.orEmpty().any { it !in ws.permissions } }
                    culprit?.let { res.getString(R.string.org_role_forbidden, it.name.orEmpty()) } ?: e.message
                } else null
            }
            actions.run(successMessage = res.getString(R.string.org_roles_saved), errorMessage = forbidden) {
                app.api.setAMembersCustomRoles(ws.id, m.userId.orEmpty(), SetMemberRolesRequest(roleIds = all.mapNotNull { it.id }.filter { it in chosen }))
                customRoles.refresh()
                app.realtime.invalidate(Topic.ROLES)
            }
        }
    }
    removing?.let { m ->
        ConfirmDialog(stringResource(R.string.settings_remove_member_confirm, m.userName.orEmpty()), onDismiss = { removing = null }, onConfirm = {
            actions.run { app.api.removeMemberFromWorkspace(ws.id, m.userId.orEmpty()); members.refresh() }
        })
    }
}

@Composable
private fun RoleChipDot(color: String?) {
    val hue = hueNamed(K.colors, color)
    androidx.compose.foundation.layout.Box(
        Modifier.padding(start = 4.dp).size(12.dp).clip(androidx.compose.foundation.shape.CircleShape).background(hue?.vivid ?: K.colors.accent),
    )
}

private val PERMISSIONS = listOf(
    "workspace.settings" to R.string.perm_workspace_settings, "members.manage" to R.string.perm_members_manage,
    "attendance.manage" to R.string.perm_attendance_manage, "attendance.view_all" to R.string.perm_attendance_view_all,
    "quotes.manage" to R.string.perm_quotes_manage, "meetings.manage" to R.string.perm_meetings_manage,
    "files.manage" to R.string.perm_files_manage, "webhooks.manage" to R.string.perm_webhooks_manage,
    "performance.manage" to R.string.perm_performance_manage, "kpi.settings" to R.string.perm_kpi_settings,
    "org.manage" to R.string.perm_org_manage, "payroll.manage" to R.string.perm_payroll_manage,
)

/** The role × permission matrix (`roles` maps a role to its permission list). */
@Composable
private fun PermissionsSection() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    val perms = rememberQuery(ws.id) { app.api.getPermissions(ws.id) }
    val matrix = remember { mutableStateMapOf<String, Set<String>>() }
    LaunchedEffect(perms.data) {
        perms.data?.roles?.forEach { (role, list) -> matrix[role] = list.toSet() }
    }
    QueryContent(perms) {
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
            listOf("admin", "member").forEach { role ->
                item { SectionHeader(stringResource(roleRes(role))) }
                item {
                    KCard(Modifier.padding(horizontal = 16.dp)) {
                        PERMISSIONS.filter { ws.permInUse(it.first) }.forEach { (p, label) ->
                            val on = p in matrix[role].orEmpty()
                            SwitchRow(stringResource(label), on, onChange = { matrix[role] = if (it) matrix[role].orEmpty() + p else matrix[role].orEmpty() - p })
                        }
                    }
                }
            }
            item {
                PrimaryButton(stringResource(R.string.common_save), loading = actions.busy, enabled = ws.isHolder, modifier = Modifier.fillMaxWidth().padding(16.dp), onClick = {
                    actions.run {
                        app.api.updatePermissions(
                            ws.id,
                            UpdateRolePermissionsRequest(roles = matrix.mapValues { (_, v) -> v.toList() }),
                        )
                        perms.refresh()
                    }
                })
            }
        }
    }
}

@Composable
private fun WorkspaceResources() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current.id
    val api = app.api
    val source = remember(ws) {
        ResourceSource(
            notes = { api.listWorkspaceNotes(ws, limit = 100).items.orEmpty().map { Resource(it.id.orEmpty(), it.title.orEmpty(), it.content, null, "${it.createdBy?.name.orEmpty()} · ${fmtDate(it.updatedAt)}") } },
            links = { api.listWorkspaceLinks(ws, limit = 100).items.orEmpty().map { Resource(it.id.orEmpty(), it.title.orEmpty(), null, it.url, it.createdBy?.name.orEmpty()) } },
            files = { api.listWorkspaceFiles(ws, limit = 100).items.orEmpty().map { Resource(it.id.orEmpty(), it.title ?: it.fileName.orEmpty(), null, it.fileUrl, "${formatBytes(it.sizeBytes)} · ${fmtDate(it.createdAt)}") } },
            createNote = { t, c -> api.createWorkspaceNote(ws, CreateWorkspaceNoteRequest(content = c, title = t)) },
            updateNote = { id, t, c -> api.updateWorkspaceNote(ws, id, UpdateWorkspaceNoteRequest(content = c, title = t)) },
            deleteNote = { api.deleteWorkspaceNote(ws, it) },
            createLink = { t, u -> api.createWorkspaceLink(ws, CreateWorkspaceLinkRequest(title = t, url = u)) },
            deleteLink = { api.deleteWorkspaceLink(ws, it) },
            uploadKind = "workspace_file", owner = ws,
            createFile = { f -> api.createWorkspaceFile(ws, CreateWorkspaceFileRequest(f.contentType, f.fileName, f.fileUrl, f.sizeBytes, f.fileName)) },
            deleteFile = { api.deleteWorkspaceFile(ws, it) },
        )
    }
    ResourcesPane("workspace:$ws", source)
}

@Composable
private fun LabelsSection() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    // The endpoint needs the project ids (as on the web); called without them it returned nothing.
    val labels = rememberQuery(ws.id, topics = setOf(Topic.LABELS, Topic.PROJECTS)) {
        val projects = app.api.allProjects(ws.id)
        if (projects.isEmpty()) emptyList<Pair<String, com.kairso.app.data.api.generated.TaskLabelResponse>>()
        else {
            val names = projects.associate { it.id to it.name.orEmpty() }
            app.api.listTaskLabelsAcrossProjects(ws.id, projectIds = projects.mapNotNull { it.id }.joinToString(",")).items.orEmpty()
                .map { names[it.projectId].orEmpty() to it }
        }
    }
    QueryContent(labels) { list ->
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(vertical = 8.dp)) {
            if (list.isEmpty()) item { EmptyState(stringResource(R.string.labels_empty)) }
            list.groupBy { it.first }.forEach { (project, rows) ->
                item(key = "h$project") { SectionHeader(project, count = rows.size) }
                items(rows, key = { it.second.id.orEmpty() }) { (_, l) -> Row(Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) { LabelChip(l.name, l.color) } }
            }
        }
    }
}

// ---- Operations ----------------------------------------------------------------------

@Composable
private fun AttendanceSettingsSection() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val ctx = LocalContext.current
    val res = LocalResources.current
    val actions = rememberActions()
    val settings = rememberQuery(ws.id, topics = setOf(Topic.ATTENDANCE)) { app.api.getAttendanceSettings(ws.id) }
    val f = remember { mutableStateMapOf<String, String>() }
    var validate by remember { mutableStateOf(false) }
    var weekOpen by remember { mutableStateOf(false) }
    LaunchedEffect(settings.data) {
        settings.data?.let { s ->
            f["lat"] = s.companyLatitude?.toString().orEmpty(); f["lng"] = s.companyLongitude?.toString().orEmpty()
            f["radius"] = s.allowedRadiusMeters?.toString().orEmpty(); f["ssid"] = s.companyWifiSSID.orEmpty(); f["bssid"] = s.companyWifiBSSID.orEmpty()
            validate = s.validationEnabled == true
        }
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp)) {
        item {
            KCard { SwitchRow(stringResource(R.string.cal_settings_validate), validate, { validate = it }) }
            listOf("lat" to R.string.cal_settings_lat, "lng" to R.string.cal_settings_lng, "radius" to R.string.cal_settings_radius, "ssid" to R.string.cal_settings_wifi, "bssid" to R.string.cal_settings_wifi)
                .forEach { (k, label) ->
                    OutlinedTextField(
                        f[k].orEmpty(), { f[k] = it }, label = { Text(stringResource(label) + if (k == "bssid") " (BSSID)" else "") }, singleLine = true,
                        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = if (k in setOf("lat", "lng", "radius")) KeyboardType.Decimal else KeyboardType.Text),
                        modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
                    )
                }
            TextButton(onClick = {
                actions.run {
                    val b = attendanceCheckBody(ctx)
                    b.latitude?.let { f["lat"] = it.toString() }; b.longitude?.let { f["lng"] = it.toString() }
                    b.wifiSSID?.let { f["ssid"] = it }; b.wifiBSSID?.let { f["bssid"] = it }
                }
            }) { Text(stringResource(R.string.cal_settings_use_here)) }
            PrimaryButton(stringResource(R.string.common_save), loading = actions.busy, modifier = Modifier.fillMaxWidth(), onClick = {
                actions.run(successMessage = res.getString(R.string.common_saved)) {
                    app.api.configureAttendanceSettings(
                        ws.id,
                        UpsertAttendanceSettingRequest(
                            allowedRadiusMeters = f["radius"]?.toIntOrNull(), companyLatitude = parseDecimal(f["lat"].orEmpty()), companyLongitude = parseDecimal(f["lng"].orEmpty()),
                            companyWifiBSSID = f["bssid"], companyWifiSSID = f["ssid"], validationEnabled = validate,
                        ),
                    )
                    settings.refresh()
                }
            })
            SectionHeader(stringResource(R.string.settings_work_week))
            KCard { ListRow(stringResource(R.string.cal_workspace_week), onClick = { weekOpen = true }) }
        }
    }
    if (weekOpen) WorkWeekEditor(
        stringResource(R.string.cal_workspace_week),
        load = { app.api.getWorkWeek(ws.id) }, save = { app.api.setWorkWeek(ws.id, it) }, onDismiss = { weekOpen = false },
    )
}

@Composable
private fun KpiSettingsSection() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val res = LocalResources.current
    val actions = rememberActions()
    val s = rememberQuery(ws.id, topics = setOf(Topic.PERFORMANCE)) { app.api.getKpiSettings(ws.id) }
    val f = remember { mutableStateMapOf<String, String>() }
    LaunchedEffect(s.data) {
        s.data?.let {
            f["progress"] = fmtNumber(it.progressWeight); f["quality"] = fmtNumber(it.qualityWeight); f["punctuality"] = fmtNumber(it.punctualityWeight)
            f["initiative"] = fmtNumber(it.initiativeWeight); f["customer"] = fmtNumber(it.customerWeight); f["attitude"] = fmtNumber(it.attitudeWeight)
        }
    }
    val keys = listOf("progress" to R.string.kpi_progress, "quality" to R.string.kpi_quality, "punctuality" to R.string.kpi_punctuality, "initiative" to R.string.kpi_initiative, "customer" to R.string.kpi_customer, "attitude" to R.string.kpi_attitude)
    val sum = keys.sumOf { parseDecimal(f[it.first].orEmpty()) ?: 0.0 }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp)) {
        item { Text(stringResource(R.string.kpi_weights_hint) + " (${fmtNumber(sum)})", color = if (sum == 100.0) K.colors.inkMuted else K.colors.danger) }
        keys.forEach { (k, label) ->
            item {
                OutlinedTextField(f[k].orEmpty(), { f[k] = it }, label = { Text(stringResource(label)) }, singleLine = true,
                    keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth().padding(top = 8.dp))
            }
        }
        item {
            PrimaryButton(stringResource(R.string.common_save), loading = actions.busy, modifier = Modifier.fillMaxWidth().padding(top = 16.dp), onClick = {
                fun v(k: String) = parseDecimal(f[k].orEmpty())
                actions.run(successMessage = res.getString(R.string.common_saved)) {
                    app.api.updateKpiSettings(ws.id, UpsertKPISettingsRequest(v("attitude"), v("customer"), v("initiative"), v("progress"), v("punctuality"), v("quality")))
                    s.refresh()
                }
            })
        }
    }
}

@Composable
private fun FileSettingsSection() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val res = LocalResources.current
    val actions = rememberActions()
    val s = rememberQuery(ws.id) { app.api.getFileSettings(ws.id) }
    var max by remember { mutableStateOf("") }
    var types by remember { mutableStateOf("") }
    LaunchedEffect(s.data) { s.data?.let { max = it.maxFileSizeMb?.toString().orEmpty(); types = it.allowedTypes.orEmpty() } }
    Column(Modifier.padding(16.dp)) {
        OutlinedTextField(max, { max = it }, label = { Text(stringResource(R.string.files_max_size)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(types, { types = it }, label = { Text(stringResource(R.string.files_allowed_types)) }, supportingText = { Text(stringResource(R.string.files_allowed_types_hint)) }, modifier = Modifier.fillMaxWidth().padding(top = 8.dp))
        PrimaryButton(stringResource(R.string.common_save), loading = actions.busy, modifier = Modifier.fillMaxWidth().padding(top = 16.dp), onClick = {
            actions.run(successMessage = res.getString(R.string.common_saved)) { app.api.updateFileSettings(ws.id, UpsertFileSettingsRequest(allowedTypes = types, maxFileSizeMb = max.toLongOrNull())) }
        })
    }
}

@Composable
private fun QuoteSettingsSection() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val res = LocalResources.current
    val actions = rememberActions()
    val s = rememberQuery(ws.id, topics = setOf(Topic.QUOTES)) { app.api.getQuoteSettings(ws.id) }
    val f = remember { mutableStateMapOf<String, String>() }
    LaunchedEffect(s.data) {
        s.data?.let {
            f["companyName"] = it.companyName.orEmpty(); f["taxCode"] = it.taxCode.orEmpty(); f["address"] = it.address.orEmpty(); f["phone"] = it.phone.orEmpty()
            f["email"] = it.email.orEmpty(); f["website"] = it.website.orEmpty(); f["bankInfo"] = it.bankInfo.orEmpty(); f["numberPrefix"] = it.numberPrefix.orEmpty()
            f["defaultCurrency"] = it.defaultCurrency.orEmpty(); f["defaultValidDays"] = it.defaultValidDays?.toString().orEmpty()
            f["defaultVatRate"] = it.defaultVatRate?.let { v -> fmtNumber(v) }.orEmpty(); f["defaultTerms"] = it.defaultTerms.orEmpty()
        }
    }
    val fields = listOf(
        "companyName" to R.string.quote_settings_company, "taxCode" to R.string.quote_settings_tax_code, "address" to R.string.common_address,
        "phone" to R.string.common_phone, "email" to R.string.common_email, "website" to R.string.quote_settings_website, "bankInfo" to R.string.quote_settings_bank,
        "numberPrefix" to R.string.quote_settings_prefix, "defaultCurrency" to R.string.quote_currency, "defaultValidDays" to R.string.quote_settings_valid_days,
        "defaultVatRate" to R.string.quote_vat_rate, "defaultTerms" to R.string.quote_terms,
    )
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp)) {
        fields.forEach { (k, label) ->
            item {
                OutlinedTextField(f[k].orEmpty(), { f[k] = it }, label = { Text(stringResource(label)) }, minLines = if (k in setOf("bankInfo", "defaultTerms", "address")) 2 else 1,
                    modifier = Modifier.fillMaxWidth().padding(top = 6.dp))
            }
        }
        item {
            PrimaryButton(stringResource(R.string.common_save), loading = actions.busy, modifier = Modifier.fillMaxWidth().padding(top = 16.dp), onClick = {
                actions.run(successMessage = res.getString(R.string.common_saved)) {
                    val cur = s.data
                    app.api.updateQuoteSettings(
                        ws.id,
                        QuoteSettingsRequest(
                            address = f["address"], bankInfo = f["bankInfo"], companyName = f["companyName"], defaultCurrency = f["defaultCurrency"]?.ifBlank { null },
                            defaultTerms = f["defaultTerms"], defaultValidDays = f["defaultValidDays"]?.toIntOrNull(), defaultVatRate = parseDecimal(f["defaultVatRate"].orEmpty()),
                            email = f["email"], logoUrl = cur?.logoUrl, numberPrefix = f["numberPrefix"], phone = f["phone"], signatureUrl = cur?.signatureUrl,
                            taxCode = f["taxCode"], website = f["website"],
                        ),
                    )
                    s.refresh()
                }
            })
        }
    }
}

// ---- System ------------------------------------------------------------------------

@Composable
private fun WebhooksSection() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val res = LocalResources.current
    val actions = rememberActions()
    val hooks = rememberQuery(ws.id) { app.api.listWebhooks(ws.id) }
    var editing by remember { mutableStateOf<WebhookResponse?>(null) }
    var creating by remember { mutableStateOf(false) }
    // Nested in the section screen's Scaffold: no window insets again (that left a big gap on top).
    Scaffold(
        contentWindowInsets = WindowInsets(0),
        floatingActionButton = { KFab(stringResource(R.string.webhook_new)) { creating = true } },
        containerColor = K.colors.surface,
    ) { pad ->
        QueryContent(hooks, Modifier.padding(pad)) { list ->
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp)) {
                if (list.isEmpty()) item { EmptyState(stringResource(R.string.webhook_empty)) }
                items(list, key = { it.id.orEmpty() }) { h ->
                    ListRow(
                        h.name.orEmpty(),
                        subtitle = listOfNotNull(h.url, h.lastStatus?.let { "HTTP $it" }, (h.failureCount ?: 0).takeIf { it > 0 }?.let { pluralStringResource(R.plurals.webhook_failures, it, it) }).joinToString(" · "),
                        trailing = { Pill(stringResource(if (h.enabled == true) R.string.common_enabled else R.string.common_disabled), if (h.enabled == true) K.colors.green else K.colors.amber) },
                        onClick = { editing = h },
                    )
                    KDivider()
                }
            }
        }
    }
    if (creating || editing != null) {
        val h = editing
        var enabled by remember { mutableStateOf(h?.enabled ?: true) }
        var deleting by remember { mutableStateOf(false) }
        val deliveries = rememberQuery(h?.id) { h?.id?.let { runCatching { app.api.listWebhookDeliveries(ws.id, it) }.getOrDefault(emptyList()) }.orEmpty() }
        FormDialog(
            stringResource(if (h == null) R.string.webhook_new else R.string.common_edit),
            listOf(
                FormField("name", stringResource(R.string.common_name), h?.name.orEmpty(), required = true),
                FormField("url", stringResource(R.string.common_url), h?.url.orEmpty(), keyboard = KeyboardType.Uri, required = true),
                FormField("token", stringResource(R.string.webhook_secret), h?.token.orEmpty()),
            ),
            onDismiss = { creating = false; editing = null },
            extra = {
                SwitchRow(stringResource(R.string.common_enabled), enabled, { enabled = it })
                if (h != null) {
                    TextButton(onClick = { actions.run(successMessage = res.getString(R.string.webhook_test_sent)) { app.api.testWebhook(ws.id, h.id.orEmpty()); deliveries.refresh() } }) {
                        Text(stringResource(R.string.webhook_test))
                    }
                    deliveries.data.orEmpty().take(5).forEach { d ->
                        Text("${if (d.success == true) "✓" else "✗"} ${d.eventType.orEmpty()} · ${d.statusCode ?: "—"} · ${relativeTime(d.createdAt)}", style = MaterialTheme.typography.bodySmall, color = K.colors.inkMuted)
                    }
                    TextButton(onClick = { deleting = true }) { Text(stringResource(R.string.common_delete), color = K.colors.danger) }
                }
            },
        ) { v ->
            val body = WebhookRequest(enabled = enabled, name = v["name"], token = v["token"]?.ifBlank { null }, url = v["url"])
            actions.run { if (h == null) app.api.createWebhook(ws.id, body) else app.api.updateWebhook(ws.id, h.id.orEmpty(), body); hooks.refresh() }
        }
        if (deleting && h != null) ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { deleting = false }, onConfirm = {
            actions.run { app.api.deleteWebhook(ws.id, h.id.orEmpty()); editing = null; hooks.refresh() }
        })
    }
}

@Composable
private fun AuditSection() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val history = rememberQuery(ws.id, topics = setOf(Topic.WORKSPACES)) { app.api.listWorkspaceUpdateHistory(ws.id, limit = 100).items.orEmpty() }
    QueryContent(history) { list ->
        LazyColumn(Modifier.fillMaxSize()) {
            if (list.isEmpty()) item { EmptyState(stringResource(R.string.task_no_history)) }
            items(list, key = { it.id.orEmpty() }) { h ->
                ListRow(
                    stringResource(R.string.common_changed_from_to, h.field.orEmpty(), h.oldValue ?: "—", h.newValue ?: "—"),
                    subtitle = "${h.changedBy?.name.orEmpty()} · ${relativeTime(h.createdAt)}", titleMaxLines = 3,
                    leading = { Avatar(h.changedBy?.name, url = h.changedBy?.avatar, size = 28.dp, profileId = h.changedBy?.id) },
                )
                KDivider()
            }
        }
    }
}

@Composable
private fun AboutSection() {
    val app = LocalApp.current
    val ctx = LocalContext.current
    Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        KCard {
            ListRow(stringResource(R.string.app_name), subtitle = stringResource(R.string.common_version, BuildConfig.VERSION_NAME), leading = { Icon(Solar.UserId, null, tint = K.colors.accent) })
            com.kairso.app.ui.components.UpdateRow()
            ListRow(stringResource(R.string.settings_server, app.session.current.serverUrl), titleMaxLines = 2)
        }
        Text(stringResource(R.string.about_body), color = K.colors.inkMuted)
        TextButton(onClick = { com.kairso.app.ui.components.openUrl(ctx, "https://kairso.com") }) { Text("kairso.com") }
    }
}

@Composable
fun WhatsNewScreen() {
    val app = LocalApp.current
    val nav = LocalNav.current
    val list = rememberQuery { app.api.listWhatsNew(limit = 30).items.orEmpty() }
    Scaffold(topBar = { KTopBar(stringResource(R.string.nav_whats_new), onBack = { nav.back() }) }, containerColor = K.colors.bg) { pad ->
        QueryContent(list, Modifier.padding(pad)) { releases ->
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp)) {
                if (releases.isEmpty()) item { EmptyState(stringResource(R.string.whats_new_empty)) }
                items(releases, key = { it.id.orEmpty() }) { r ->
                    KCard(Modifier.fillMaxWidth().padding(bottom = 12.dp)) {
                        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(r.version.orEmpty(), style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
                                Text(fmtDate(r.publishedAt), color = K.colors.inkFaint, style = MaterialTheme.typography.bodySmall)
                            }
                            r.notes.orEmpty().forEach { n ->
                                Row(verticalAlignment = Alignment.Top) {
                                    when (n.type?.value) {
                                        "bug_fix" -> Pill(stringResource(R.string.whats_new_fix), K.colors.rose)
                                        "improvement" -> Pill(stringResource(R.string.whats_new_improvement), K.colors.blue)
                                        else -> Pill(stringResource(R.string.whats_new_feature), K.colors.green)
                                    }
                                    Text(n.content.orEmpty(), modifier = Modifier.padding(start = 8.dp).weight(1f))
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

