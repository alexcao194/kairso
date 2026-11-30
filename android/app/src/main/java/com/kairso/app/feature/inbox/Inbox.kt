package com.kairso.app.feature.inbox

import com.kairso.app.ui.icons.Solar
import com.kairso.app.domain.NotificationKind
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.material.icons.filled.Feedback
import androidx.compose.material.icons.filled.Verified
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.lazy.itemsIndexed
import com.kairso.app.ui.components.IconTile
import com.kairso.app.ui.components.GroupItem
import com.kairso.app.ui.components.PillTabs
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.filled.Inbox
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.api.generated.NotificationResponse
import com.kairso.app.data.api.generated.ReadNotificationsRequest
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.notificationHue
import com.kairso.app.domain.notificationKind
import com.kairso.app.domain.relativeTime
import com.kairso.app.feature.home.dataMap
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.ErrorState
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.LoadingBox
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Page
import com.kairso.app.ui.components.loadMoreItem
import com.kairso.app.ui.components.plainText
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberPaged
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.shell.notificationRoute
import com.kairso.app.ui.theme.K

@Composable
fun InboxScreen() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val actions = rememberActions()
    var filter by rememberSaveable { mutableStateOf("all") }
    val list = rememberPaged(ws.id, topics = setOf(Topic.NOTIFICATIONS)) { page ->
        app.api.listNotifications(ws.id, limit = 30, page = page).let { Page(it.items.orEmpty(), it.hasMore == true) }
    }

    fun markRead(ids: List<String>) {
        if (ids.isEmpty()) return
        actions.run {
            app.api.readNotifications(ws.id, ReadNotificationsRequest(ids = ids))
            app.realtime.invalidate(Topic.NOTIFICATIONS)
        }
    }

    fun open(n: NotificationResponse) {
        if (n.readAt == null) markRead(listOf(n.id.orEmpty()))
        notificationRoute(n.dataMap())?.let { nav.go(it) }
    }

    Scaffold(
        topBar = {
            KTopBar(
                stringResource(R.string.nav_inbox), showMenu = true,
                actions = {
                    IconButton(onClick = { markRead(list.items.filter { it.readAt == null }.mapNotNull { it.id }) }) {
                        Icon(Solar.Checklist, stringResource(R.string.notif_mark_all_read))
                    }
                },
            )
        },
        containerColor = K.colors.surface,
    ) { pad ->
        Column(Modifier.padding(pad).fillMaxSize()) {
            val unreadCount = list.items.count { it.readAt == null }
            PillTabs(
                listOf("all" to stringResource(R.string.notif_all), "unread" to stringResource(R.string.notif_unread)),
                selected = filter, onSelect = { filter = it }, counts = mapOf("unread" to unreadCount),
            )
            PullToRefreshBox(isRefreshing = list.loading && list.items.isNotEmpty(), onRefresh = { list.refresh() }) {
                val shown = if (filter == "unread") list.items.filter { it.readAt == null } else list.items
                when {
                    list.items.isEmpty() && list.loading -> LoadingBox()
                    list.items.isEmpty() && list.error != null -> ErrorState(list.error, onRetry = { list.refresh() })
                    else -> LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(top = 8.dp, bottom = 24.dp)) {
                        if (shown.isEmpty()) item {
                            EmptyState(stringResource(if (filter == "unread") R.string.notif_empty_unread else R.string.notif_empty), icon = Solar.Inbox)
                        }
                        itemsIndexed(shown, key = { _, n -> n.id.orEmpty() }) { i, n ->
                            GroupItem(i, shown.size, dividerStart = 70.dp) { NotificationRow(n) { open(n) } }
                        }
                        loadMoreItem(list)
                    }
                }
            }
        }
    }
}

private fun kindIcon(kind: NotificationKind): ImageVector = when (kind) {
    NotificationKind.Task -> Solar.CheckCircle
    NotificationKind.Comment -> Solar.Chat
    NotificationKind.Approval -> Solar.Verified
    NotificationKind.Attendance -> Solar.Clock
    NotificationKind.Member -> Solar.UsersGroup
    NotificationKind.Feedback -> Solar.Feedback
    NotificationKind.Other -> Solar.Bell
}

/** Notification: type icon, title + time, two lines of body; unread ones are bold with a dot. */
@Composable
private fun NotificationRow(n: NotificationResponse, onClick: () -> Unit) {
    val unread = n.readAt == null
    val kind = notificationKind(n.dataMap()["type"])
    Row(
        Modifier.fillMaxWidth().clickable(onClick = onClick).heightIn(min = 72.dp).padding(horizontal = 16.dp, vertical = 14.dp),
    ) {
        IconTile(kindIcon(kind), notificationHue(K.colors, kind), 40.dp)
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    n.title.orEmpty(), style = MaterialTheme.typography.bodyLarge, fontWeight = if (unread) FontWeight.SemiBold else FontWeight.Medium,
                    maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f),
                )
                Spacer(Modifier.width(8.dp))
                Text(relativeTime(n.createdAt), style = MaterialTheme.typography.bodySmall, color = if (unread) K.colors.accent else K.colors.inkFaint)
            }
            Row(verticalAlignment = Alignment.Top) {
                Text(plainText(n.body), style = MaterialTheme.typography.bodyMedium, color = K.colors.inkMuted, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                if (unread) {
                    Spacer(Modifier.width(8.dp))
                    Box(Modifier.padding(top = 6.dp).size(8.dp).clip(CircleShape).background(K.colors.accent))
                }
            }
        }
    }
}
