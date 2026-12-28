package com.kairso.app.feature.profile

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.api.ApiException
import com.kairso.app.data.api.generated.MemberProfileResponse
import com.kairso.app.data.api.generated.WorkspaceRole
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.roleRes
import com.kairso.app.feature.org.RoleChips
import com.kairso.app.feature.org.rolesByMember
import com.kairso.app.feature.payroll.BankAccountRow
import com.kairso.app.feature.payroll.BankQrButton
import com.kairso.app.feature.payroll.MyPayList
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.IconTile
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PropertyRow
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.copyText
import com.kairso.app.ui.components.openUrl
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.shell.SignOutDialog
import com.kairso.app.ui.theme.Hue
import com.kairso.app.ui.theme.K

/**
 * A member's profile. The user's own ([userId] null or theirs) also has the account menu, their pay
 * and their bank accounts to edit; someone else's never shows pay.
 */
@Composable
fun ProfileScreen(userId: String?) {
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    Scaffold(topBar = { KTopBar(stringResource(R.string.settings_profile), onBack = { nav.back() }) }, containerColor = K.colors.bg) { pad ->
        if (userId == null || userId == ws.me?.id) OwnProfile(Modifier.padding(pad)) else MemberProfile(userId, Modifier.padding(pad))
    }
}

@Composable
private fun OwnProfile(modifier: Modifier) {
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    var signingOut by remember { mutableStateOf(false) }
    val p = ws.me.let { u ->
        MemberProfileResponse(
            alias = u?.alias, avatar = u?.avatar, bio = u?.bio, birthday = u?.birthday, email = u?.email, name = u?.name,
            nickname = u?.nickname, phone = u?.phone, role = WorkspaceRole.entries.firstOrNull { it.value == ws.role }, userId = u?.id,
        )
    }
    MyPayList(modifier) {
        item { ProfileHeader(p) }
        item {
            KCard(Modifier.padding(horizontal = 16.dp)) {
                MenuRow(R.string.settings_notifications, Solar.Bell, K.colors.rose) { nav.settings("notifications") }
                KDivider(start = 60.dp)
                MenuRow(R.string.nav_settings, Solar.Settings, K.colors.blue) { nav.go("settings") }
                KDivider(start = 60.dp)
                MenuRow(R.string.nav_members, Solar.UsersGroup, K.colors.violet) { nav.settings("members") }
                KDivider(start = 60.dp)
                MenuRow(R.string.nav_whats_new, Solar.Stars, K.colors.amber) { nav.go("whats-new") }
                KDivider(start = 60.dp)
                MenuRow(R.string.nav_sign_out, Solar.Logout, K.colors.rose) { signingOut = true }
            }
        }
        profileInfo(p, onEdit = { nav.settings("profile") })
    }
    if (signingOut) SignOutDialog { signingOut = false }
}

@Composable
private fun MenuRow(label: Int, icon: ImageVector, hue: Hue, onClick: () -> Unit) =
    ListRow(stringResource(label), leading = { IconTile(icon, hue, 30.dp) }, onClick = onClick)

@Composable
private fun MemberProfile(userId: String, modifier: Modifier) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val ctx = LocalContext.current
    val res = LocalResources.current
    val actions = rememberActions()
    val profile = rememberQuery(ws.id, userId, topics = setOf(Topic.MEMBERS)) { app.api.aMembersProfile(ws.id, userId) }
    val accounts = rememberQuery(ws.id, userId, ws.payrollOn, topics = setOf(Topic.PAYROLL)) { if (ws.payrollOn) app.api.aMembersBankAccounts(ws.id, userId) else emptyList() }
    if (profile.data == null && (profile.error as? ApiException)?.status == 404) {
        EmptyState(stringResource(R.string.profile_not_found), modifier, icon = Solar.User)
        return
    }
    QueryContent(profile, modifier) { p ->
        LazyColumn(modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
            item { ProfileHeader(p) }
            profileInfo(p)
            if (ws.payrollOn) item {
                SectionHeader(stringResource(R.string.bank_accounts))
                KCard(Modifier.fillMaxWidth().padding(horizontal = 16.dp)) {
                    QueryContent(accounts) { list ->
                        if (list.isEmpty()) Text(stringResource(R.string.bank_none), Modifier.padding(16.dp), color = K.colors.inkFaint)
                        list.forEachIndexed { i, a ->
                            if (i > 0) KDivider()
                            BankAccountRow(a) {
                                BankQrButton(a)
                                IconButton(onClick = {
                                    actions.run(successMessage = res.getString(R.string.profile_account_copied)) { copyText(ctx, a.accountNumber.orEmpty()) }
                                }) { Icon(Solar.Copy, stringResource(R.string.common_copy), tint = K.colors.inkFaint) }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ProfileHeader(p: MemberProfileResponse) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val roles = rememberQuery(ws.id, topics = setOf(Topic.ROLES, Topic.MEMBERS)) { app.api.listCustomRoles(ws.id) }
    Row(Modifier.fillMaxWidth().padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
        Avatar(p.name, url = p.avatar, size = 72.dp)
        Spacer(Modifier.width(16.dp))
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(p.name.orEmpty(), style = MaterialTheme.typography.titleLarge)
            Text(
                listOfNotNull(p.alias?.let { "@$it" }, p.nickname?.ifBlank { null }).joinToString(" · "),
                style = MaterialTheme.typography.bodyMedium, color = K.colors.inkFaint,
            )
            p.role?.value?.let { r ->
                Pill(stringResource(roleRes(r)), if (r == "holder") K.colors.violet else if (r == "admin") K.colors.blue else K.colors.green)
            }
            RoleChips(rolesByMember(roles.data)[p.userId].orEmpty(), max = 6)
        }
    }
}

private fun LazyListScope.profileInfo(p: MemberProfileResponse, onEdit: (() -> Unit)? = null) = item {
    val ctx = LocalContext.current
    SectionHeader(stringResource(R.string.profile_info), action = onEdit?.let { { TextButton(onClick = it) { Text(stringResource(R.string.common_edit)) } } })
    KCard(Modifier.padding(horizontal = 16.dp)) {
        InfoRow(R.string.common_email, p.email) { openUrl(ctx, "mailto:$it") }
        KDivider()
        InfoRow(R.string.profile_phone, p.phone) { openUrl(ctx, "tel:" + it.filterNot(Char::isWhitespace)) }
        KDivider()
        InfoRow(R.string.profile_birthday, p.birthday?.ifBlank { null }?.let { fmtDate(it) })
        KDivider()
        InfoRow(R.string.profile_bio, p.bio)
    }
}

@Composable
private fun InfoRow(label: Int, value: String?, onOpen: ((String) -> Unit)? = null) {
    val v = value?.ifBlank { null }
    PropertyRow(stringResource(label), onClick = if (v != null && onOpen != null) ({ onOpen(v) }) else null) {
        Text(v ?: "—", color = if (v == null) K.colors.inkFaint else if (onOpen != null) K.colors.accentInk else K.colors.ink)
    }
}
