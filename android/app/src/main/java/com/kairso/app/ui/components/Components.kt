package com.kairso.app.ui.components

import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import com.kairso.app.ui.icons.Solar
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.material3.TextField
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.filled.Inbox
import androidx.compose.material3.Button
import androidx.compose.material3.Badge
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.ListItem
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.Tab
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.foundation.selection.selectable
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil3.compose.AsyncImage
import com.kairso.app.R
import com.kairso.app.data.api.generated.TaskStatus
import com.kairso.app.domain.hueFor
import com.kairso.app.domain.initials
import com.kairso.app.domain.priorityHue
import com.kairso.app.domain.priorityLabelRes
import com.kairso.app.domain.statusColors
import com.kairso.app.domain.statusLabelRes
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.Hue
import com.kairso.app.ui.theme.K
import com.kairso.app.ui.theme.MonoFamily

// ---- Scaffolding ---------------------------------------------------------------

@Composable
fun KTopBar(
    title: String,
    subtitle: String? = null,
    onBack: (() -> Unit)? = null,
    navigationIcon: (@Composable () -> Unit)? = null,
    /** Tab roots: the user's avatar (their profile) starts the bar, the workspace's (the menu) ends it. */
    showMenu: Boolean = false,
    actions: @Composable RowScope.() -> Unit = {},
) {
    val root = showMenu && onBack == null
    TopAppBar(
        colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.background, scrolledContainerColor = MaterialTheme.colorScheme.background),
        expandedHeight = if (root) 72.dp else TopAppBarDefaults.TopAppBarExpandedHeight,
        title = {
            Column {
                Text(
                    title, style = if (root) MaterialTheme.typography.headlineMedium else MaterialTheme.typography.titleLarge,
                    maxLines = 1, overflow = TextOverflow.Ellipsis,
                )
                if (subtitle != null) Text(subtitle, style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        },
        navigationIcon = {
            when {
                onBack != null -> IconButton(onClick = onBack) { Icon(Solar.ArrowLeft, stringResource(R.string.common_back)) }
                navigationIcon != null -> navigationIcon()
                root -> com.kairso.app.ui.shell.ProfileButton()
            }
        },
        actions = {
            actions()
            if (showMenu) com.kairso.app.ui.shell.MenuButton()
        },
    )
}

/** Shows loading, error (with retry) or the data of a [QueryState]. */
@Composable
fun <T> QueryContent(state: QueryState<T>, modifier: Modifier = Modifier, content: @Composable (T) -> Unit) {
    val data = state.data
    when {
        data != null -> content(data)
        state.error != null -> ErrorState(state.error, modifier = modifier, onRetry = { state.refresh() })
        else -> LoadingBox(modifier)
    }
}

@Composable
fun LoadingBox(modifier: Modifier = Modifier) {
    Box(modifier.fillMaxSize().padding(32.dp), contentAlignment = Alignment.Center) {
        CircularProgressIndicator(strokeWidth = 2.dp, modifier = Modifier.size(28.dp))
    }
}

@Composable
fun ErrorState(error: Throwable?, modifier: Modifier = Modifier, onRetry: (() -> Unit)? = null) {
    Column(modifier.fillMaxWidth().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Icon(Solar.DangerCircle, null, tint = K.colors.danger, modifier = Modifier.size(32.dp))
        Text(stringResource(R.string.common_error), style = MaterialTheme.typography.titleSmall)
        error?.message?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint, maxLines = 3) }
        if (onRetry != null) OutlinedButton(onClick = onRetry) { Text(stringResource(R.string.common_retry)) }
    }
}

@Composable
fun EmptyState(text: String, modifier: Modifier = Modifier, icon: ImageVector = Solar.Inbox, action: (@Composable () -> Unit)? = null) {
    Column(modifier.fillMaxWidth().padding(horizontal = 32.dp, vertical = 48.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Icon(icon, null, tint = K.colors.inkDisabled, modifier = Modifier.size(36.dp))
        Text(text, style = MaterialTheme.typography.bodyMedium, color = K.colors.inkFaint)
        action?.invoke()
    }
}

fun LazyListScope.loadMoreItem(state: PagedState<*>) {
    if (state.hasMore) item {
        Box(Modifier.fillMaxWidth().padding(12.dp), contentAlignment = Alignment.Center) {
            if (state.loading) CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp)
            else TextButton(onClick = { state.loadMore() }) { Text(stringResource(R.string.common_load_more)) }
        }
    }
}

/** Material 3 filled card, the default container for grouped content. */
@Composable
fun KCard(modifier: Modifier = Modifier, padding: PaddingValues = PaddingValues(0.dp), onClick: (() -> Unit)? = null, content: @Composable ColumnScope.() -> Unit) {
    val colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow)
    val shape = MaterialTheme.shapes.medium
    if (onClick != null) Card(onClick = onClick, modifier = modifier, shape = shape, colors = colors) { Column(Modifier.padding(padding), content = content) }
    else Card(modifier = modifier, shape = shape, colors = colors) { Column(Modifier.padding(padding), content = content) }
}

/** List subheader: a quiet title above a group, optional count and action. */
@Composable
fun SectionHeader(title: String, modifier: Modifier = Modifier, count: Int? = null, action: (@Composable () -> Unit)? = null) {
    Row(modifier.fillMaxWidth().heightIn(min = 44.dp).padding(start = 20.dp, end = 8.dp, top = 12.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(title, style = MaterialTheme.typography.titleMedium)
        if (count != null && count > 0) {
            Spacer(Modifier.width(8.dp))
            Text(count.toString(), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Spacer(Modifier.weight(1f))
        action?.invoke()
    }
}

@Composable
fun KDivider(modifier: Modifier = Modifier, start: Dp = 16.dp) = HorizontalDivider(modifier.padding(start = start), color = K.colors.border, thickness = 0.5.dp)

/** Material 3 list item (one, two or three lines). */
@Composable
fun ListRow(
    title: String,
    modifier: Modifier = Modifier,
    subtitle: String? = null,
    leading: (@Composable () -> Unit)? = null,
    trailing: (@Composable () -> Unit)? = null,
    titleMaxLines: Int = 1,
    /** Extra content under the subtitle (chips, badges). */
    below: (@Composable () -> Unit)? = null,
    onClick: (() -> Unit)? = null,
) {
    val text: (@Composable () -> Unit)? = if (!subtitle.isNullOrBlank()) ({ Text(subtitle, maxLines = 3, overflow = TextOverflow.Ellipsis) }) else null
    val supporting: (@Composable () -> Unit)? = if (below == null) text else ({
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) { text?.invoke(); below() }
    })
    val colors = ListItemDefaults.colors(containerColor = Color.Transparent)
    val headline: @Composable () -> Unit = { Text(title, maxLines = titleMaxLines, overflow = TextOverflow.Ellipsis) }
    if (onClick != null) {
        ListItem(onClick = onClick, modifier = modifier, leadingContent = leading, trailingContent = trailing, supportingContent = supporting, colors = colors, content = headline)
    } else {
        ListItem(modifier = modifier, leadingContent = leading, trailingContent = trailing, supportingContent = supporting, colors = colors, content = headline)
    }
}

/** Label (108dp or wider) + value row used in detail screens. */
@Composable
fun PropertyRow(label: String, modifier: Modifier = Modifier, onClick: (() -> Unit)? = null, content: @Composable RowScope.() -> Unit) {
    Row(
        modifier
            .fillMaxWidth()
            .heightIn(min = 44.dp)
            .then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier)
            .padding(horizontal = 16.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // At least 108dp so values line up; longer labels ("Thành viên liên quan") grow instead of wrapping.
        Text(label, style = MaterialTheme.typography.bodyMedium, color = K.colors.inkFaint, modifier = Modifier.widthIn(min = 108.dp, max = 170.dp).padding(end = 10.dp))
        Row(Modifier.weight(1f), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp), content = content)
    }
}

// ---- Chips & badges -----------------------------------------------------------------

@Composable
fun Pill(text: String, hue: Hue, modifier: Modifier = Modifier, dot: Boolean = false) {
    Row(
        modifier.clip(CircleShape).background(hue.soft).padding(horizontal = 8.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (dot) {
            Box(Modifier.size(6.dp).clip(CircleShape).background(hue.vivid))
            Spacer(Modifier.width(5.dp))
        }
        Text(text, color = hue.ink, style = MaterialTheme.typography.labelSmall, maxLines = 1)
    }
}

@Composable
fun StatusChip(status: TaskStatus?, modifier: Modifier = Modifier) {
    val c = statusColors(K.colors, status)
    Row(
        modifier.clip(CircleShape).background(c.bg).padding(horizontal = 8.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(6.dp).clip(CircleShape).background(c.dot))
        Spacer(Modifier.width(5.dp))
        Text(stringResource(statusLabelRes(status)), color = c.fg, style = MaterialTheme.typography.labelSmall, maxLines = 1)
    }
}

@Composable
fun StatusDot(status: TaskStatus?, size: Dp = 8.dp) {
    Box(Modifier.size(size).clip(CircleShape).background(statusColors(K.colors, status).dot))
}

/**
 * Priority as a small glyph: 3/2/1 signal bars for P1/P2/P3, a red "!" tile for P0 (urgent).
 * [showLabel] adds the name, for detail screens.
 */
@Composable
fun PriorityTag(level: Int?, modifier: Modifier = Modifier, showLabel: Boolean = false) {
    if (level == null) return
    val hue = priorityHue(K.colors, level)
    val label = stringResource(priorityLabelRes(level))
    Row(modifier.semantics(mergeDescendants = true) { contentDescription = label }, verticalAlignment = Alignment.CenterVertically) {
        if (level <= 0) {
            Box(Modifier.size(14.dp).clip(RoundedCornerShape(4.dp)).background(hue.vivid), contentAlignment = Alignment.Center) {
                Text("!", color = Color.White, fontSize = 10.sp, fontWeight = FontWeight.Bold, lineHeight = 10.sp)
            }
        } else {
            val filled = 4 - level
            val off = MaterialTheme.colorScheme.outlineVariant
            Row(Modifier.size(14.dp), horizontalArrangement = Arrangement.spacedBy(2.dp), verticalAlignment = Alignment.Bottom) {
                (1..3).forEach { i ->
                    Box(Modifier.width(3.dp).height((4 + 4 * (i - 1)).dp).clip(RoundedCornerShape(1.dp)).background(if (i <= filled) hue.vivid else off))
                }
            }
        }
        if (showLabel) {
            Spacer(Modifier.width(6.dp))
            Text(label, color = hue.ink, style = MaterialTheme.typography.labelMedium)
        }
    }
}

@Composable
fun LabelChip(name: String?, color: String?, modifier: Modifier = Modifier) {
    val parsed = parseColor(color)
    Row(
        modifier.clip(RoundedCornerShape(50)).border(1.dp, K.colors.border, RoundedCornerShape(50)).padding(horizontal = 7.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(7.dp).clip(CircleShape).background(parsed ?: K.colors.inkFaint))
        Spacer(Modifier.width(4.dp))
        Text(name.orEmpty(), style = MaterialTheme.typography.labelSmall, color = K.colors.inkMuted, maxLines = 1)
    }
}

fun parseColor(hex: String?): Color? = runCatching {
    val h = hex?.trim()?.removePrefix("#") ?: return null
    val v = h.toLong(16)
    when (h.length) {
        6 -> Color(0xFF000000 or v)
        8 -> Color(v)
        else -> null
    }
}.getOrNull()

/** Count in a Material badge (error colors for "needs attention"). */
@Composable
fun CountBadge(count: Int, modifier: Modifier = Modifier, danger: Boolean = false) {
    if (count <= 0) return
    Badge(
        modifier = modifier,
        containerColor = if (danger) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.secondaryContainer,
        contentColor = if (danger) MaterialTheme.colorScheme.onError else MaterialTheme.colorScheme.onSecondaryContainer,
    ) { Text(if (count > 99) "99+" else count.toString()) }
}

@Composable
fun Mono(text: String, modifier: Modifier = Modifier, color: Color = K.colors.inkFaint, size: Int = 12) {
    Text(text, modifier = modifier, fontFamily = MonoFamily, fontSize = size.sp, color = color, maxLines = 1)
}

// ---- People ----------------------------------------------------------------------

@Composable
fun Avatar(
    name: String?, modifier: Modifier = Modifier, url: String? = null, size: Dp = 28.dp, seed: String? = null,
    /** The person's user id: the avatar then opens their profile. Not for sheets, which would cover it. */
    profileId: String? = null,
) {
    val hue = hueFor(K.colors, seed ?: name)
    val link = if (profileId.isNullOrEmpty()) Modifier else {
        val nav = LocalNav.current
        Modifier.clickable(onClickLabel = stringResource(R.string.profile_view_of, name.orEmpty()), role = Role.Button) { nav.profile(profileId) }
    }
    Box(modifier.size(size).clip(CircleShape).background(hue.vivid).then(link), contentAlignment = Alignment.Center) {
        Text(initials(name), color = Color.White, fontSize = (size.value * 0.38f).sp, fontWeight = FontWeight.SemiBold)
        if (!url.isNullOrBlank()) {
            AsyncImage(model = url, contentDescription = name, contentScale = ContentScale.Crop, modifier = Modifier.size(size).clip(CircleShape))
        }
    }
}

@Composable
fun AvatarGroup(people: List<Pair<String?, String?>>, size: Dp = 22.dp, max: Int = 3) {
    Row {
        people.take(max).forEachIndexed { i, (name, url) ->
            Avatar(name, Modifier.offset(x = (-6 * i).dp).border(1.5.dp, MaterialTheme.colorScheme.surfaceContainerLow, CircleShape), url = url, size = size)
        }
        if (people.size > max) {
            Box(
                Modifier.offset(x = (-6 * max).dp).size(size).clip(CircleShape).background(K.colors.border),
                contentAlignment = Alignment.Center,
            ) { Text("+${people.size - max}", fontSize = 10.sp, color = K.colors.inkMuted) }
        }
    }
}

// ---- Metrics ---------------------------------------------------------------------

data class Metric(val label: String, val value: String, val hue: Hue, val icon: ImageVector, val onClick: (() -> Unit)? = null)

/**
 * Metrics as a grid of tiles: tinted icon, big number, label. Two columns, or three when
 * the count is odd (so no tile is left alone on a row).
 */
@Composable
fun MetricStrip(metrics: List<Metric>, modifier: Modifier = Modifier) {
    val cols = if (metrics.size % 2 == 1 && metrics.size > 1) 3 else 2
    Column(modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        metrics.chunked(cols).forEach { pair ->
            if (cols == 3) {
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    pair.forEach { m ->
                        KCard(Modifier.weight(1f), onClick = m.onClick) {
                            Column(Modifier.padding(12.dp)) {
                                IconTile(m.icon, m.hue, 32.dp)
                                Spacer(Modifier.height(10.dp))
                                Text(m.value, style = MaterialTheme.typography.headlineSmall, maxLines = 1)
                                Text(m.label, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            }
                        }
                    }
                    repeat(cols - pair.size) { Spacer(Modifier.weight(1f)) }
                }
                return@forEach
            }
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                pair.forEach { m ->
                    KCard(Modifier.weight(1f), onClick = m.onClick) {
                        Row(Modifier.padding(14.dp), verticalAlignment = Alignment.CenterVertically) {
                            IconTile(m.icon, m.hue, 36.dp)
                            Spacer(Modifier.weight(1f))
                            Text(m.value, style = MaterialTheme.typography.headlineMedium)
                        }
                        Text(
                            m.label, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1,
                            overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(start = 14.dp, end = 14.dp, bottom = 14.dp),
                        )
                    }
                }
                if (pair.size == 1) Spacer(Modifier.weight(1f))
            }
        }
    }
}

@Composable
fun IconTile(icon: ImageVector, hue: Hue, size: Dp = 32.dp) {
    Box(Modifier.size(size).clip(CircleShape).background(hue.soft), contentAlignment = Alignment.Center) {
        Icon(icon, null, tint = hue.ink, modifier = Modifier.size(size * 0.55f))
    }
}

@Composable
fun ProgressRow(done: Int, total: Int, modifier: Modifier = Modifier) {
    val p = if (total == 0) 0f else done.toFloat() / total
    LinearProgressIndicator(
        progress = { p },
        modifier = modifier.fillMaxWidth().height(6.dp).clip(CircleShape),
        color = K.colors.green.vivid,
        trackColor = MaterialTheme.colorScheme.surfaceContainerHigh,
        drawStopIndicator = {},
        gapSize = 0.dp,
    )
}

// ---- Controls --------------------------------------------------------------------

@Composable
fun PrimaryButton(text: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, loading: Boolean = false, icon: ImageVector? = null) {
    Button(
        onClick = onClick,
        enabled = enabled && !loading,
        modifier = modifier.heightIn(min = 48.dp),
    ) {
        if (loading) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
        else if (icon != null) Icon(icon, null, Modifier.size(18.dp))
        if (loading || icon != null) Spacer(Modifier.width(8.dp))
        Text(text)
    }
}

@Composable
fun SecondaryButton(text: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, icon: ImageVector? = null, danger: Boolean = false) {
    OutlinedButton(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier.heightIn(min = 48.dp),
        colors = if (danger) ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error) else ButtonDefaults.outlinedButtonColors(),
    ) {
        if (icon != null) {
            Icon(icon, null, Modifier.size(18.dp))
            Spacer(Modifier.width(8.dp))
        }
        Text(text)
    }
}

/** Horizontally scrolling single-choice chips (filters, tabs within a screen). */
@Composable
fun <T> ChipRow(options: List<T>, selected: T, label: @Composable (T) -> String, onSelect: (T) -> Unit, modifier: Modifier = Modifier) {
    Row(modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        options.forEach { o ->
            FilterChip(selected = o == selected, onClick = { onSelect(o) }, label = { Text(label(o)) })
        }
    }
}

@Composable
fun ScreenSurface(modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    Surface(modifier.fillMaxSize(), color = K.colors.bg, content = content)
}

// ---- Modern building blocks ------------------------------------------------------------

/** Tab with neutral text (the indicator carries the accent), for Primary(Scrollable)TabRow. */
@Composable
fun KTab(selected: Boolean, onClick: () -> Unit, text: @Composable () -> Unit) {
    Tab(
        selected = selected, onClick = onClick, text = text,
        selectedContentColor = MaterialTheme.colorScheme.onSurface,
        unselectedContentColor = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

/** Segmented pill switcher: the selected option is a solid pill, others plain text. */
@Composable
fun <T> PillTabs(options: List<Pair<T, String>>, selected: T, onSelect: (T) -> Unit, modifier: Modifier = Modifier, counts: Map<T, Int> = emptyMap()) {
    Row(
        modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp)
            .clip(CircleShape).background(MaterialTheme.colorScheme.surfaceContainerHigh).padding(4.dp),
    ) {
        options.forEach { (key, label) ->
            val on = key == selected
            Row(
                Modifier.weight(1f).clip(CircleShape)
                    .background(if (on) MaterialTheme.colorScheme.surfaceContainerLowest else Color.Transparent)
                    .selectable(on, role = Role.Tab, onClick = { onSelect(key) })
                    .heightIn(min = 36.dp).padding(horizontal = 8.dp),
                horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    label, maxLines = 1, overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.labelLarge.copy(fontWeight = if (on) FontWeight.SemiBold else FontWeight.Medium),
                    color = if (on) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                )
                counts[key]?.takeIf { it > 0 }?.let {
                    Spacer(Modifier.width(6.dp))
                    Text(it.toString(), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
    }
}

/** Primary floating action with the accent fill (not the pale container default). */
@Composable
fun KFab(text: String, onClick: () -> Unit) {
    ExtendedFloatingActionButton(
        onClick = onClick, icon = { Icon(Icons.Default.Add, null) }, text = { Text(text) },  // plain +: Solar has none
        containerColor = MaterialTheme.colorScheme.primary, contentColor = MaterialTheme.colorScheme.onPrimary,
        shape = CircleShape,
    )
}

/**
 * Item of an inset group in a LazyColumn: white rounded card spanning consecutive items
 * (first rounds the top, last the bottom), with an inset divider between items.
 */
@Composable
fun GroupItem(index: Int, count: Int, modifier: Modifier = Modifier, dividerStart: Dp = 52.dp, content: @Composable () -> Unit) {
    val r = 20.dp
    val shape = RoundedCornerShape(
        topStart = if (index == 0) r else 0.dp, topEnd = if (index == 0) r else 0.dp,
        bottomStart = if (index == count - 1) r else 0.dp, bottomEnd = if (index == count - 1) r else 0.dp,
    )
    Column(modifier.fillMaxWidth().padding(horizontal = 16.dp).clip(shape).background(MaterialTheme.colorScheme.surfaceContainerLow)) {
        content()
        if (index < count - 1) HorizontalDivider(Modifier.padding(start = dividerStart), color = MaterialTheme.colorScheme.outlineVariant, thickness = 0.5.dp)
    }
}

/** Filled, fully rounded search field (no underline), as in current Google apps. */
@Composable
fun SearchField(value: String, onValueChange: (String) -> Unit, placeholder: String, modifier: Modifier = Modifier) {
    TextField(
        value, onValueChange, placeholder = { Text(placeholder) }, singleLine = true,
        leadingIcon = { Icon(Solar.Search, null) },
        shape = CircleShape,
        colors = TextFieldDefaults.colors(
            focusedContainerColor = MaterialTheme.colorScheme.surfaceContainerHigh, unfocusedContainerColor = MaterialTheme.colorScheme.surfaceContainerHigh,
            focusedIndicatorColor = Color.Transparent, unfocusedIndicatorColor = Color.Transparent,
        ),
        modifier = modifier.fillMaxWidth(),
    )
}

/** A row of round color swatches (hex strings); the selected one gets a ring and a check. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
fun ColorSwatches(colors: List<String>, selected: String?, modifier: Modifier = Modifier, onSelect: (String) -> Unit) {
    androidx.compose.foundation.layout.FlowRow(modifier, horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        colors.forEach { hex ->
            val on = hex.equals(selected, ignoreCase = true)
            Box(
                Modifier.size(32.dp).clip(CircleShape)
                    .border(if (on) 2.dp else 0.dp, if (on) K.colors.ink else Color.Transparent, CircleShape)
                    .padding(if (on) 3.dp else 0.dp).clip(CircleShape)
                    .background(parseColor(hex) ?: K.colors.inkFaint)
                    .clickable { onSelect(hex) }
                    .semantics { contentDescription = hex },
                contentAlignment = Alignment.Center,
            ) {
                if (on) Icon(androidx.compose.material.icons.Icons.Default.Check, null, tint = Color.White, modifier = Modifier.size(16.dp))
            }
        }
    }
}
