package com.kairso.app.feature.threads

import com.kairso.app.ui.icons.Solar
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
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
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.api.generated.ThreadResponse
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.relativeTime
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.ChipRow
import com.kairso.app.ui.components.CountBadge
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.ErrorState
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.LoadingBox
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.Page
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.StatusDot
import com.kairso.app.ui.components.loadMoreItem
import com.kairso.app.ui.components.plainText
import com.kairso.app.ui.components.rememberPaged
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.K

@Composable
fun ThreadsScreen() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    var filter by rememberSaveable { mutableStateOf("all") }
    val list = rememberPaged(ws.id, topics = setOf(Topic.COMMENTS)) { page ->
        app.api.listThreads(ws.id, limit = 30, page = page).let { Page(it.items.orEmpty(), it.hasMore == true) }
    }
    Scaffold(topBar = { KTopBar(stringResource(R.string.threads_title), showMenu = true) }, containerColor = K.colors.surface) { pad ->
        Column(Modifier.padding(pad).fillMaxSize()) {
            ChipRow(
                listOf("all", "unread", "mentions"), filter,
                label = {
                    stringResource(when (it) { "unread" -> R.string.threads_filter_unread; "mentions" -> R.string.threads_filter_mentions; else -> R.string.common_all })
                },
                onSelect = { filter = it },
            )
            KDivider()
            PullToRefreshBox(isRefreshing = list.loading && list.items.isNotEmpty(), onRefresh = { list.refresh() }) {
                val shown = list.items.filter {
                    when (filter) {
                        "unread" -> (it.unreadCommentCount ?: 0) > 0
                        "mentions" -> it.mentioned == true
                        else -> true
                    }
                }
                when {
                    list.items.isEmpty() && list.loading -> LoadingBox()
                    list.items.isEmpty() && list.error != null -> ErrorState(list.error, onRetry = { list.refresh() })
                    else -> LazyColumn(Modifier.fillMaxSize()) {
                        if (shown.isEmpty()) item { EmptyState(stringResource(R.string.threads_empty), icon = Solar.Chat) }
                        items(shown, key = { it.id.orEmpty() }) { t ->
                            ThreadRow(t) { nav.task(t.id.orEmpty()) }
                            KDivider()
                        }
                        loadMoreItem(list)
                    }
                }
            }
        }
    }
}

@Composable
private fun ThreadRow(t: ThreadResponse, onClick: () -> Unit) {
    val c = t.latestComment
    val unread = (t.unreadCommentCount ?: 0) > 0
    Row(Modifier.fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 16.dp, vertical = 12.dp)) {
        Avatar(c?.authorName, url = c?.authorAvatar, size = 36.dp, profileId = c?.authorId)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                StatusDot(t.status)
                Mono(t.code.orEmpty())
                if (t.mentioned == true) Pill(stringResource(R.string.threads_mentioned), K.colors.violet)
                Spacer(Modifier.weight(1f))
                Text(relativeTime(c?.createdAt ?: t.updatedAt), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint)
            }
            Text(
                t.title.orEmpty(), style = MaterialTheme.typography.bodyLarge, maxLines = 1, overflow = TextOverflow.Ellipsis,
                fontWeight = if (unread) FontWeight.SemiBold else FontWeight.Normal,
            )
            if (c != null) Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    "${c.authorName.orEmpty()}: ${plainText(c.content)}",
                    style = MaterialTheme.typography.bodyMedium, color = K.colors.inkMuted, maxLines = 2, overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                CountBadge(t.unreadCommentCount ?: 0, danger = true)
            }
        }
    }
}
