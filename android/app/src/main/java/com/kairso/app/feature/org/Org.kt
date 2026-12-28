package com.kairso.app.feature.org

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.kairso.app.R
import com.kairso.app.data.allMembers
import com.kairso.app.data.api.ApiException
import com.kairso.app.data.api.generated.FloorDetailResponse
import com.kairso.app.data.api.generated.FloorResponse
import com.kairso.app.data.api.generated.LayoutItem
import com.kairso.app.data.api.generated.OfficeResponse
import com.kairso.app.data.api.generated.OrgNodeResponse
import com.kairso.app.data.api.generated.RoleResponse
import com.kairso.app.data.api.generated.SeatResponse
import com.kairso.app.data.api.generated.SetSeatRequest
import com.kairso.app.data.api.generated.WorkspaceMemberResponse
import com.kairso.app.data.realtime.Topic
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTab
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LoadingBox
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PrimaryButton
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.SearchField
import com.kairso.app.ui.components.SecondaryButton
import com.kairso.app.ui.components.ChipRow
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.Hue
import com.kairso.app.ui.theme.K
import com.kairso.app.ui.theme.KColors
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sin

// ---- Custom roles (shared with the member list) ---------------------------------------

/** One of the nine UI hues by name (`blue`, `violet`…), or null for the default colour. */
fun hueNamed(k: KColors, name: String?): Hue? = when (name) {
    "blue" -> k.blue; "violet" -> k.violet; "pink" -> k.pink; "rose" -> k.rose; "orange" -> k.orange
    "amber" -> k.amber; "green" -> k.green; "teal" -> k.teal; "cyan" -> k.cyan
    else -> null
}

private fun accentHue(k: KColors) = Hue(ink = k.accent, soft = k.accentSoft, line = k.accent, vivid = k.accent)

/** userId → custom roles they hold, in role order (web: rolesByMember). */
fun rolesByMember(roles: List<RoleResponse>?): Map<String, List<RoleResponse>> {
    val out = mutableMapOf<String, MutableList<RoleResponse>>()
    roles.orEmpty().sortedBy { it.position ?: 0 }.forEach { r -> r.memberIds.orEmpty().forEach { out.getOrPut(it) { mutableListOf() } += r } }
    return out
}

@Composable
fun RoleChip(role: RoleResponse) {
    Pill(role.name.orEmpty(), hueNamed(K.colors, role.color) ?: accentHue(K.colors), dot = true)
}

/** Chips for the custom roles a member holds; [max] folds the rest into “+n”. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun RoleChips(held: List<RoleResponse>, max: Int = 3, modifier: Modifier = Modifier) {
    if (held.isEmpty()) return
    FlowRow(modifier, horizontalArrangement = Arrangement.spacedBy(4.dp), verticalArrangement = Arrangement.spacedBy(4.dp), itemVerticalAlignment = Alignment.CenterVertically) {
        held.take(max).forEach { RoleChip(it) }
        if (held.size > max) Text("+${held.size - max}", style = MaterialTheme.typography.labelSmall, color = K.colors.inkFaint)
    }
}

// ---- Screen ---------------------------------------------------------------------------

/** “Tổ chức”: the org chart and the office map, read-first (editing stays on the web). */
@Composable
fun OrgScreen(initialTab: String) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    var tab by rememberSaveable { mutableStateOf(if (initialTab == "office") "office" else "chart") }
    var floorId by rememberSaveable { mutableStateOf<String?>(null) }
    var focusUser by remember { mutableStateOf<String?>(null) }
    val members = rememberQuery(ws.id, topics = setOf(Topic.MEMBERS)) { app.api.allMembers(ws.id).filter { it.status?.value != "pending" } }
    val roles = rememberQuery(ws.id, topics = setOf(Topic.ROLES, Topic.MEMBERS)) { app.api.listCustomRoles(ws.id) }
    val office = rememberQuery(ws.id, topics = setOf(Topic.OFFICE)) { app.api.getTheOfficeMap(ws.id) }
    val byUser = members.data.orEmpty().associateBy { it.userId.orEmpty() }
    val held = rolesByMember(roles.data)
    val tabs = listOf("chart" to R.string.org_tab_chart, "office" to R.string.org_tab_office)
    Scaffold(
        topBar = {
            Column {
                KTopBar(stringResource(R.string.nav_org), onBack = { nav.back() })
                PrimaryTabRow(selectedTabIndex = tabs.indexOfFirst { it.first == tab }.coerceAtLeast(0), containerColor = MaterialTheme.colorScheme.background, contentColor = MaterialTheme.colorScheme.onSurface) {
                    tabs.forEach { (k, l) -> KTab(tab == k, onClick = { tab = k }, text = { Text(stringResource(l)) }) }
                }
            }
        },
        containerColor = K.colors.surface,
    ) { pad ->
        Box(Modifier.padding(pad).fillMaxSize()) {
            if (tab == "office") {
                OfficeTab(office, byUser, held, floorId, focusUser, onFloor = { floorId = it }, onFocus = { focusUser = it })
            } else {
                ChartTab(byUser, held, office.data, onShowSeat = { seat ->
                    floorId = seat.floorId; focusUser = seat.userId; tab = "office"
                })
            }
        }
    }
}

// ---- Org chart ------------------------------------------------------------------------

private class OrgTree(nodes: List<OrgNodeResponse>) {
    val byId = nodes.associateBy { it.id.orEmpty() }
    private val children = nodes.groupBy { n -> n.parentId?.takeIf { it in byId } }.mapValues { e -> e.value.sortedBy { it.position ?: 0 } }
    private val peopleCount = mutableMapOf<String, Int>()

    fun kids(id: String?) = children[id].orEmpty()

    fun people(id: String): Int = peopleCount.getOrPut(id) { kids(id).sumOf { (if (it.kind == "person") 1 else 0) + people(it.id.orEmpty()) } }

    /** Unit names above [id], root first. */
    fun path(id: String): List<String> {
        val out = mutableListOf<String>()
        var cur = byId[id]?.parentId
        var guard = 0
        while (cur != null && guard++ < 64) {
            val n = byId[cur] ?: break
            if (n.kind == "unit") out.add(0, n.name.orEmpty())
            cur = n.parentId
        }
        return out
    }
}

private data class ChartRow(val node: OrgNodeResponse, val depth: Int, val hasKids: Boolean)

@Composable
private fun ChartTab(
    byUser: Map<String, WorkspaceMemberResponse>,
    held: Map<String, List<RoleResponse>>,
    office: OfficeResponse?,
    onShowSeat: (SeatResponse) -> Unit,
) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val chart = rememberQuery(ws.id, topics = setOf(Topic.ORG_CHART)) { app.api.getTheOrgChart(ws.id) }
    var search by rememberSaveable { mutableStateOf("") }
    var collapsed by rememberSaveable { mutableStateOf(listOf<String>()) }
    var open by remember { mutableStateOf<OrgNodeResponse?>(null) }
    QueryContent(chart) { data ->
        val nodes = data.nodes.orEmpty()
        val tree = remember(nodes) { OrgTree(nodes) }
        val nameOf = { n: OrgNodeResponse -> if (n.kind == "person") byUser[n.userId]?.userName ?: n.name.orEmpty() else n.name.orEmpty() }
        val rows = remember(tree, collapsed, search, byUser, held) {
            val q = search.trim().lowercase()
            if (q.isNotEmpty()) {
                // A person matches by name, alias or the name of a role they hold; a unit by name or subtitle.
                nodes.filter { n ->
                    nameOf(n).lowercase().contains(q) ||
                        (n.kind == "unit" && n.title.orEmpty().lowercase().contains(q)) ||
                        byUser[n.userId]?.userAlias.orEmpty().lowercase().contains(q) ||
                        held[n.userId].orEmpty().any { it.name.orEmpty().lowercase().contains(q) }
                }
                    .map { ChartRow(it, 0, false) }
            } else buildList {
                fun walk(parent: String?, depth: Int) {
                    tree.kids(parent).forEach { n ->
                        val id = n.id.orEmpty()
                        val kids = tree.kids(id).isNotEmpty()
                        add(ChartRow(n, depth, kids))
                        if (kids && id !in collapsed) walk(id, depth + 1)
                    }
                }
                walk(null, 0)
            }
        }
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
            item { SearchField(search, { search = it }, stringResource(R.string.org_search), Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) }
            if (nodes.isEmpty()) item { EmptyState(stringResource(R.string.org_empty_chart), icon = Solar.UsersGroup) }
            items(rows, key = { it.node.id.orEmpty() }) { row ->
                val n = row.node
                val id = n.id.orEmpty()
                ChartNodeRow(
                    node = n, depth = row.depth, name = nameOf(n),
                    member = byUser[n.userId], roles = held[n.userId].orEmpty(),
                    people = if (n.kind == "unit") tree.people(id) else 0,
                    reports = tree.kids(id).size,
                    signers = if (!ws.kpiOn) emptyList() else listOfNotNull(
                        byUser[n.kpiControllerId]?.userName?.let { stringResource(R.string.org_kpi_controller, it) },
                        byUser[n.kpiApproverId]?.userName?.let { stringResource(R.string.org_kpi_approver, it) },
                    ),
                    path = if (search.isNotBlank()) tree.path(id).joinToString(" › ") else null,
                    expanded = if (row.hasKids) id !in collapsed else null,
                    onToggle = { collapsed = if (id in collapsed) collapsed - id else collapsed + id },
                    onClick = { if (n.kind == "person") open = n else if (row.hasKids) collapsed = if (id in collapsed) collapsed - id else collapsed + id },
                )
            }
            if (nodes.isNotEmpty() && ws.can("org.manage")) item {
                Text(stringResource(R.string.org_edit_on_web), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint, modifier = Modifier.padding(16.dp))
            }
        }
    }
    open?.let { n ->
        val m = byUser[n.userId]
        val seat = office?.seats.orEmpty().firstOrNull { it.userId == n.userId }
        PersonSheet(
            name = m?.userName ?: n.name.orEmpty(), alias = m?.userAlias, avatar = m?.userAvatar, seed = n.userId,
            title = n.title, path = chart.data?.nodes?.let { OrgTree(it).path(n.id.orEmpty()).joinToString(" › ") },
            roles = held[n.userId].orEmpty(), seat = seat?.let { floorLabel(office, it.floorId) },
            onDismiss = { open = null },
            onShowSeat = seat?.let { s -> { open = null; onShowSeat(s) } },
        )
    }
}

@Composable
private fun ChartNodeRow(
    node: OrgNodeResponse, depth: Int, name: String, member: WorkspaceMemberResponse?, roles: List<RoleResponse>,
    people: Int, reports: Int, signers: List<String>, path: String?, expanded: Boolean?, onToggle: () -> Unit, onClick: () -> Unit,
) {
    val hue = hueNamed(K.colors, node.color)
    val unit = node.kind == "unit"
    Row(
        Modifier.fillMaxWidth().clickable(onClick = onClick).heightIn(min = 56.dp)
            .padding(start = (8 + 18 * min(depth, 6)).dp, end = 16.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(32.dp).clip(CircleShape).clickable(enabled = expanded != null, onClick = onToggle), contentAlignment = Alignment.Center) {
            if (expanded != null) Icon(
                if (expanded) Solar.AltArrowDown else Solar.AltArrowRight,
                stringResource(if (expanded) R.string.org_collapse else R.string.org_expand),
                tint = K.colors.inkFaint, modifier = Modifier.size(18.dp),
            )
        }
        Row(
            Modifier.weight(1f).clip(RoundedCornerShape(12.dp))
                .background(if (unit) (hue?.soft ?: MaterialTheme.colorScheme.surfaceContainerLow) else MaterialTheme.colorScheme.surfaceContainerLow)
                .border(1.dp, hue?.line ?: K.colors.border, RoundedCornerShape(12.dp))
                .padding(horizontal = 10.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (unit) {
                Box(Modifier.size(34.dp).clip(RoundedCornerShape(10.dp)).background(hue?.vivid ?: K.colors.accent), contentAlignment = Alignment.Center) {
                    Icon(Solar.UsersGroup, null, tint = Color.White, modifier = Modifier.size(18.dp))
                }
            } else Avatar(name, url = member?.userAvatar, size = 34.dp, seed = node.userId, profileId = node.userId)
            Spacer(Modifier.width(10.dp))
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(name, style = MaterialTheme.typography.bodyLarge.copy(fontWeight = if (unit) FontWeight.SemiBold else FontWeight.Medium), maxLines = 1, overflow = TextOverflow.Ellipsis, color = if (unit) hue?.ink ?: K.colors.ink else K.colors.ink)
                val sub = listOfNotNull(
                    node.title?.takeIf { unit && it.isNotBlank() },
                    if (unit && people > 0) pluralStringResource(R.plurals.org_people, people, people) else null,
                    if (!unit && reports > 0) pluralStringResource(R.plurals.org_reports, reports, reports) else null,
                    path?.takeIf { it.isNotBlank() },
                ).joinToString(" · ")
                if (sub.isNotEmpty()) Text(sub, style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint, maxLines = 2, overflow = TextOverflow.Ellipsis)
                signers.forEach { Text(it, style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint, maxLines = 1, overflow = TextOverflow.Ellipsis) }
                if (!unit) RoleChips(roles, max = 3, modifier = Modifier.padding(top = 2.dp))
            }
        }
    }
}

@OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)
@Composable
private fun PersonSheet(
    name: String, alias: String?, avatar: String?, seed: String?, title: String?, path: String?,
    roles: List<RoleResponse>, seat: String?, onDismiss: () -> Unit, onShowSeat: (() -> Unit)?,
    actions: (@Composable () -> Unit)? = null,
) {
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = 20.dp).padding(bottom = 20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Avatar(name, url = avatar, size = 52.dp, seed = seed)
                Spacer(Modifier.width(14.dp))
                Column(Modifier.weight(1f)) {
                    Text(name, style = MaterialTheme.typography.titleLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    val sub = listOfNotNull(alias?.let { "@$it" }, title?.takeIf { it.isNotBlank() }).joinToString(" · ")
                    if (sub.isNotEmpty()) Text(sub, style = MaterialTheme.typography.bodyMedium, color = K.colors.inkFaint)
                }
            }
            if (!path.isNullOrBlank()) Text(path, style = MaterialTheme.typography.bodyMedium, color = K.colors.inkMuted)
            if (roles.isNotEmpty()) RoleChips(roles, max = 20)
            if (seat != null) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(Solar.Routing, null, tint = K.colors.inkFaint, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text(seat, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
                    if (onShowSeat != null) TextButton(onClick = onShowSeat) { Text(stringResource(R.string.org_tab_office)) }
                }
            }
            if (!seed.isNullOrEmpty()) {
                val nav = LocalNav.current
                SecondaryButton(stringResource(R.string.profile_view_of, name), icon = Solar.User, modifier = Modifier.fillMaxWidth(), onClick = { onDismiss(); nav.profile(seed) })
            }
            actions?.invoke()
        }
    }
}

private fun floorLabel(office: OfficeResponse?, floorId: String?): String? {
    val f = office?.floors.orEmpty().firstOrNull { it.id == floorId } ?: return null
    val b = office?.buildings.orEmpty().firstOrNull { it.id == f.buildingId }
    return listOfNotNull(b?.name, f.name).joinToString(" · ")
}

// ---- Office map -----------------------------------------------------------------------

@Composable
private fun OfficeTab(
    office: com.kairso.app.ui.components.QueryState<OfficeResponse>,
    byUser: Map<String, WorkspaceMemberResponse>,
    held: Map<String, List<RoleResponse>>,
    floorId: String?,
    focusUser: String?,
    onFloor: (String?) -> Unit,
    onFocus: (String?) -> Unit,
) {
    val ws = LocalWorkspace.current
    QueryContent(office) { o ->
        val buildings = o.buildings.orEmpty().sortedBy { it.position ?: 0 }
        val floors = buildings.flatMap { b -> o.floors.orEmpty().filter { it.buildingId == b.id }.sortedBy { it.position ?: 0 } }
        if (floors.isEmpty()) {
            EmptyState(stringResource(if (buildings.isEmpty()) R.string.org_empty_office else R.string.org_empty_building), icon = Solar.Routing)
            return@QueryContent
        }
        val mine = o.seats.orEmpty().firstOrNull { it.userId == ws.me?.id }
        val current = floors.firstOrNull { it.id == floorId } ?: floors.firstOrNull { it.id == mine?.floorId } ?: floors.first()
        Column(Modifier.fillMaxSize()) {
            if (buildings.size > 1) {
                ChipRow(buildings, buildings.firstOrNull { it.id == current.buildingId }, label = { it?.name.orEmpty() }, onSelect = { b ->
                    onFloor(floors.firstOrNull { it.buildingId == b?.id }?.id)
                })
            }
            val inBuilding = floors.filter { it.buildingId == current.buildingId }
            ChipRow(inBuilding, current, label = { it.name.orEmpty() }, onSelect = { onFloor(it.id) })
            FloorView(current, o, byUser, held, mine, focusUser, onFocus, onFloor, Modifier.weight(1f))
        }
    }
}

private sealed interface FloorTap {
    data class Chair(val item: LayoutItem) : FloorTap
    data class Seat(val seat: SeatResponse) : FloorTap
}

/** Draw order: floor-level areas first, then furniture, chairs, labels on top (web: layerOf). */
private val LAYER = mapOf("zone" to 0, "room" to 1, "restroom" to 1, "kitchen" to 1, "wall" to 3, "window" to 4, "door" to 4, "column" to 4, "chair" to 6, "label" to 8)
private fun layerOf(it: LayoutItem) = (LAYER[it.type] ?: 5) * 1000 + (it.z ?: 0)

private const val AVATAR_UNITS = 44f

@OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)
@Composable
private fun FloorView(
    floorInfo: FloorResponse,
    office: OfficeResponse,
    byUser: Map<String, WorkspaceMemberResponse>,
    held: Map<String, List<RoleResponse>>,
    mine: SeatResponse?,
    focusUser: String?,
    onFocus: (String?) -> Unit,
    onFloor: (String?) -> Unit,
    modifier: Modifier = Modifier,
) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    val fid = floorInfo.id.orEmpty()
    val floor = rememberQuery(ws.id, fid, topics = setOf(Topic.OFFICE)) { app.api.getAFloor(ws.id, fid) }
    var tap by remember { mutableStateOf<FloorTap?>(null) }
    val meId = ws.me?.id
    val seatTakenMsg = stringResource(R.string.org_seat_taken)
    val savedMsg = stringResource(R.string.org_seat_saved)
    val removedMsg = stringResource(R.string.org_seat_removed)

    Column(modifier.fillMaxWidth()) {
        Box(Modifier.weight(1f).fillMaxWidth()) {
            val f = floor.data
            if (f == null || f.id != fid) {
                if (floor.error != null) QueryContent(floor) {} else LoadingBox()
            } else FloorCanvas(f, byUser, meId, focusUser, onFocused = { onFocus(null) }) { tap = it }
        }
        KDivider(start = 0.dp)
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.size(12.dp).clip(RoundedCornerShape(3.dp)).background(K.colors.green.soft).border(1.dp, K.colors.green.line, RoundedCornerShape(3.dp)))
            Spacer(Modifier.width(6.dp))
            Text(stringResource(R.string.org_free_chair), style = MaterialTheme.typography.labelMedium, color = K.colors.inkMuted)
            Spacer(Modifier.width(12.dp))
            val status = when {
                mine == null -> stringResource(R.string.org_no_seat)
                mine.floorId == fid -> stringResource(R.string.org_your_seat)
                else -> stringResource(R.string.org_seated_elsewhere, floorLabel(office, mine.floorId).orEmpty())
            }
            Text(status, style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint, modifier = Modifier.weight(1f), maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (mine != null) TextButton(onClick = { onFloor(mine.floorId); onFocus(mine.userId) }) { Text(stringResource(R.string.org_find_me)) }
        }
    }

    fun afterSeat() { floor.refresh(); app.realtime.invalidate(Topic.OFFICE) }
    val errorText = { e: Throwable -> if (e is ApiException && e.status == 409) seatTakenMsg else null }

    when (val t = tap) {
        is FloorTap.Chair -> ModalBottomSheet(onDismissRequest = { tap = null }) {
            Column(Modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = 20.dp).padding(bottom = 20.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(t.item.label?.takeIf { it.isNotBlank() } ?: stringResource(R.string.org_free_chair), style = MaterialTheme.typography.titleMedium)
                Text(floorLabel(office, fid).orEmpty(), style = MaterialTheme.typography.bodyMedium, color = K.colors.inkFaint)
                PrimaryButton(stringResource(if (mine == null) R.string.org_sit_here else R.string.org_move_here), loading = actions.busy, modifier = Modifier.fillMaxWidth(), onClick = {
                    val me = meId ?: return@PrimaryButton
                    actions.run(successMessage = savedMsg, errorMessage = errorText, onError = { afterSeat() }) {
                        app.api.seatAMember(ws.id, me, SetSeatRequest(floorId = fid, itemId = t.item.id, x = t.item.x, y = t.item.y))
                        tap = null
                        afterSeat()
                    }
                })
            }
        }
        is FloorTap.Seat -> {
            val s = t.seat
            val m = byUser[s.userId]
            val isMe = s.userId == meId
            PersonSheet(
                name = m?.userName ?: m?.userAlias.orEmpty(), alias = m?.userAlias, avatar = m?.userAvatar, seed = s.userId,
                title = if (isMe) stringResource(R.string.org_your_seat) else null, path = floorLabel(office, s.floorId),
                roles = held[s.userId].orEmpty(), seat = null, onDismiss = { tap = null }, onShowSeat = null,
                actions = if (isMe) ({
                    SecondaryButton(stringResource(R.string.org_unseat), danger = true, modifier = Modifier.fillMaxWidth(), onClick = {
                        val me = meId ?: return@SecondaryButton
                        actions.run(successMessage = removedMsg) { app.api.unseatAMember(ws.id, me); tap = null; afterSeat() }
                    })
                }) else null,
            )
        }
        null -> {}
    }
}

@Composable
private fun FloorCanvas(
    f: FloorDetailResponse,
    byUser: Map<String, WorkspaceMemberResponse>,
    meId: String?,
    focusUser: String?,
    onFocused: () -> Unit,
    onTap: (FloorTap) -> Unit,
) {
    val k = K.colors
    val density = LocalDensity.current
    val measurer = rememberTextMeasurer()
    val fw = (f.width ?: 1000).toFloat().coerceAtLeast(1f)
    val fh = (f.height ?: 800).toFloat().coerceAtLeast(1f)
    val items = remember(f.layout) { f.layout.orEmpty().sortedBy { layerOf(it) } }
    val seats = f.seats.orEmpty()
    val occupied = remember(seats) { seats.mapNotNull { s -> s.itemId?.let { it to s } }.toMap() }
    val labelColor = k.inkMuted

    BoxWithConstraints(Modifier.fillMaxSize().clipToBounds().background(MaterialTheme.colorScheme.surfaceContainerLowest)) {
        val viewW = constraints.maxWidth.toFloat()
        val viewH = constraints.maxHeight.toFloat()
        val pad = with(density) { 12.dp.toPx() }
        val fit = min((viewW - 2 * pad) / fw, (viewH - 2 * pad) / fh).coerceAtLeast(0.01f)
        val baseOffset = Offset((viewW - fw * fit) / 2, (viewH - fh * fit) / 2)
        val maxScale = max(4f, with(density) { 72.dp.toPx() } / (52f * fit))
        var scale by remember(f.id) { mutableFloatStateOf(1f) }
        var offset by remember(f.id) { mutableStateOf(baseOffset) }
        val touch = with(density) { 14.dp.toPx() }

        // "My seat" / "show on map": zoom to the person once the floor is drawn.
        LaunchedEffect(focusUser, f.id, fit) {
            val s = seats.firstOrNull { it.userId == focusUser } ?: return@LaunchedEffect
            val target = min(maxScale, max(2.5f, scale))
            scale = target
            offset = Offset(viewW / 2 - (s.x ?: 0.0).toFloat() * fit * target, viewH / 2 - (s.y ?: 0.0).toFloat() * fit * target)
            onFocused()
        }

        val latestTap by rememberUpdatedState(onTap)
        val latestSeats by rememberUpdatedState(seats)
        val latestItems by rememberUpdatedState(items)
        Box(
            Modifier.fillMaxSize()
                .pointerInput(f.id, fit) {
                    detectTransformGestures { centroid, pan, zoom, _ ->
                        val next = (scale * zoom).coerceIn(0.6f, maxScale)
                        offset = centroid - (centroid - offset) * (next / scale) + pan
                        scale = next
                    }
                }
                .pointerInput(f.id, fit) {
                    detectTapGestures { p ->
                        val ux = (p.x - offset.x) / (fit * scale)
                        val uy = (p.y - offset.y) / (fit * scale)
                        val tol = touch / (fit * scale)
                        val seat = latestSeats.minByOrNull { hypot((it.x ?: 0.0).toFloat() - ux, (it.y ?: 0.0).toFloat() - uy) }
                        if (seat != null && hypot((seat.x ?: 0.0).toFloat() - ux, (seat.y ?: 0.0).toFloat() - uy) <= AVATAR_UNITS / 2 + tol) {
                            latestTap(FloorTap.Seat(seat)); return@detectTapGestures
                        }
                        val chair = latestItems.lastOrNull { it.type == "chair" && occupied[it.id.orEmpty()] == null && hit(it, ux, uy, tol) }
                        if (chair != null) latestTap(FloorTap.Chair(chair))
                    }
                },
        ) {
            Box(
                Modifier
                    .graphicsLayer {
                        transformOrigin = TransformOrigin(0f, 0f)
                        translationX = offset.x; translationY = offset.y
                        scaleX = scale; scaleY = scale
                    }
                    .size(with(density) { (fw * fit).toDp() }, with(density) { (fh * fit).toDp() }),
            ) {
                Canvas(Modifier.fillMaxSize()) {
                    withTransform({ scale(fit, fit, pivot = Offset.Zero) }) {
                        drawRect(k.surface, size = Size(fw, fh))
                        drawRect(k.borderStrong, size = Size(fw, fh), style = Stroke(3f))
                        items.forEach { drawItem(it, k, chairState(it, occupied, meId), measurer, labelColor) }
                    }
                }
                val avatarDp = with(density) { (AVATAR_UNITS * fit).toDp() }
                seats.forEach { s ->
                    val m = byUser[s.userId]
                    val me = s.userId == meId
                    Box(
                        Modifier
                            .offset { IntOffset((((s.x ?: 0.0).toFloat() - AVATAR_UNITS / 2) * fit).toInt(), (((s.y ?: 0.0).toFloat() - AVATAR_UNITS / 2) * fit).toInt()) }
                            .size(avatarDp)
                            .border(if (me) 2.dp else 1.dp, if (me) k.accent else Color.White, CircleShape),
                    ) {
                        Avatar(m?.userName ?: m?.userAlias, url = m?.userAvatar, size = avatarDp, seed = s.userId)
                    }
                }
            }
        }
    }
}

private enum class ChairState { Free, Mine, Taken }

private fun chairState(it: LayoutItem, occupied: Map<String, SeatResponse>, meId: String?): ChairState? {
    if (it.type != "chair") return null
    val s = occupied[it.id] ?: return ChairState.Free
    return if (s.userId == meId) ChairState.Mine else ChairState.Taken
}

/** Is (ux, uy) inside [it] (rotated), with [tol] units of slack? */
private fun hit(it: LayoutItem, ux: Float, uy: Float, tol: Float): Boolean {
    val dx = ux - (it.x ?: 0.0).toFloat()
    val dy = uy - (it.y ?: 0.0).toFloat()
    val r = Math.toRadians(-(it.rotation ?: 0.0)).toFloat()
    val lx = dx * cos(r) - dy * sin(r)
    val ly = dx * sin(r) + dy * cos(r)
    return abs(lx) <= (it.w ?: 0.0).toFloat() / 2 + tol && abs(ly) <= (it.h ?: 0.0).toFloat() / 2 + tol
}

/** One layout item, in floor units (a simplified port of web/components/org/office/catalog.tsx). */
private fun DrawScope.drawItem(it: LayoutItem, k: KColors, chair: ChairState?, measurer: TextMeasurer, labelColor: Color) {
    val w = (it.w ?: 0.0).toFloat()
    val h = (it.h ?: 0.0).toFloat()
    if (w <= 0f || h <= 0f) return
    val hue = hueNamed(k, it.color)
    val fill = hue?.soft ?: k.surface
    val stroke = hue?.line ?: k.borderStrong
    val vivid = hue?.vivid ?: k.inkFaint
    val tl = Offset(-w / 2, -h / 2)
    val sz = Size(w, h)
    val sw = 1.5f
    withTransform({
        translate((it.x ?: 0.0).toFloat(), (it.y ?: 0.0).toFloat())
        rotate((it.rotation ?: 0.0).toFloat(), pivot = Offset.Zero)
    }) {
        fun box(f: Color, s: Color, r: Float = 4f, width: Float = sw) {
            drawRoundRect(f, tl, sz, CornerRadius(r))
            drawRoundRect(s, tl, sz, CornerRadius(r), style = Stroke(width))
        }
        // Rooms and zones may have corners of their own instead of the box.
        val corners = it.points.orEmpty().map { p -> Offset((p.x ?: 0.0).toFloat(), (p.y ?: 0.0).toFloat()) }
        fun area(r: Float) = androidx.compose.ui.graphics.Path().apply {
            if (corners.size > 2) {
                corners.forEachIndexed { i, p -> if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y) }
                close()
            } else addRoundRect(androidx.compose.ui.geometry.RoundRect(tl.x, tl.y, tl.x + w, tl.y + h, CornerRadius(r)))
        }
        fun at(fx: Float, fy: Float) = Offset(tl.x + w * fx, tl.y + h * fy)
        when (it.type) {
            "wall" -> drawRect(if (hue != null) vivid else k.inkMuted, tl, sz)
            "room" -> {
                val p = area(2f)
                drawPath(p, (hue?.soft ?: k.surfaceSunken).copy(alpha = 0.55f))
                drawPath(p, hue?.line ?: k.inkFaint, style = Stroke(4f))
            }
            "zone" -> {
                val p = area(10f)
                drawPath(p, hue?.soft ?: k.accentSoft)
                drawPath(p, hue?.line ?: k.accent.copy(alpha = 0.5f), style = Stroke(2f, pathEffect = PathEffect.dashPathEffect(floatArrayOf(10f, 6f))))
            }
            "door" -> {
                drawLine(k.inkMuted, tl, Offset(tl.x, tl.y + h), 2.5f)
                drawArc(k.inkFaint, 270f, 90f, false, Offset(tl.x - w, tl.y - h), Size(2 * w, 2 * h), style = Stroke(sw, pathEffect = PathEffect.dashPathEffect(floatArrayOf(4f, 4f))))
            }
            "window" -> { drawRect(k.blue.soft, tl, sz); drawRect(k.blue.line, tl, sz, style = Stroke(sw)); drawLine(k.blue.line, Offset(tl.x, 0f), Offset(-tl.x, 0f), 1f) }
            "column" -> drawRect(k.inkFaint, tl, sz)
            "stairs" -> {
                box(fill, k.borderStrong, 0f)
                val steps = max(3, (h / 24).toInt())
                for (i in 1 until steps) drawLine(k.borderStrong, Offset(tl.x, tl.y + i * h / steps), Offset(-tl.x, tl.y + i * h / steps), 1f)
            }
            "elevator" -> {
                box(fill, k.borderStrong, 0f)
                drawLine(k.borderStrong, tl, Offset(-tl.x, -tl.y), sw); drawLine(k.borderStrong, Offset(-tl.x, tl.y), Offset(tl.x, -tl.y), sw)
            }
            "desk" -> {
                box(fill, stroke)
                val bw = min(w * 0.6f, 60f)
                drawRoundRect(vivid, Offset(-bw / 2, tl.y + 6), Size(bw, 6f), CornerRadius(2f))
            }
            "desk_l" -> {
                val d = min(w, h) * 0.42f
                val path = androidx.compose.ui.graphics.Path().apply {
                    moveTo(tl.x, tl.y); lineTo(tl.x + w, tl.y); lineTo(tl.x + w, tl.y + d); lineTo(tl.x + d, tl.y + d); lineTo(tl.x + d, tl.y + h); lineTo(tl.x, tl.y + h); close()
                }
                drawPath(path, fill); drawPath(path, stroke, style = Stroke(sw))
            }
            "table_rect" -> box(fill, stroke, min(w, h) * 0.18f)
            "table_round", "plant" -> {
                drawOval(if (it.type == "plant") (hue?.soft ?: k.green.soft) else fill, tl, sz)
                drawOval(if (it.type == "plant") (hue?.line ?: k.green.line) else stroke, tl, sz, style = Stroke(sw))
            }
            "chair" -> {
                val (cf, cs) = when (chair) {
                    ChairState.Free -> k.green.soft to k.green.line
                    ChairState.Mine -> k.accentSoft to k.accent
                    else -> fill to stroke
                }
                drawRoundRect(cf, Offset(tl.x + w * 0.08f, tl.y + h * 0.18f), Size(w * 0.84f, h * 0.76f), CornerRadius(w * 0.18f))
                drawRoundRect(cs, Offset(tl.x + w * 0.08f, tl.y + h * 0.18f), Size(w * 0.84f, h * 0.76f), CornerRadius(w * 0.18f), style = Stroke(if (chair == ChairState.Free) 2.5f else sw))
                drawRoundRect(if (chair == ChairState.Free) k.green.vivid else if (hue != null) vivid else k.borderStrong, Offset(tl.x + w * 0.12f, tl.y), Size(w * 0.76f, h * 0.2f), CornerRadius(h * 0.08f))
            }
            "locker" -> {
                box(fill, stroke, 2f)
                val doors = max(2, Math.round(w / 40))
                for (i in 1 until doors) drawLine(stroke, at(i.toFloat() / doors, 0f), at(i.toFloat() / doors, 1f), 1f)
            }
            "bed" -> {
                box(fill, stroke, 6f)
                drawRoundRect(hue?.soft ?: k.surfaceSunken, at(0.14f, 0.05f), Size(w * 0.72f, h * 0.16f), CornerRadius(6f))
                drawRoundRect(stroke, at(0.14f, 0.05f), Size(w * 0.72f, h * 0.16f), CornerRadius(6f), style = Stroke(sw))
                drawLine(stroke, at(0f, 0.29f), at(1f, 0.29f), sw); drawLine(stroke, at(0f, 0.36f), at(1f, 0.36f), sw)
            }
            "fridge" -> {
                box(fill, stroke, 5f)
                drawLine(stroke, at(0f, 0.8f), at(1f, 0.8f), sw); drawLine(stroke, at(0.16f, 0.9f), at(0.42f, 0.9f), 3f)
                val ice = k.blue.vivid
                drawLine(ice, at(0.5f, 0.2f), at(0.5f, 0.6f), sw); drawLine(ice, at(0.33f, 0.3f), at(0.67f, 0.5f), sw); drawLine(ice, at(0.67f, 0.3f), at(0.33f, 0.5f), sw)
            }
            "server" -> {
                box(fill, stroke, 3f)
                val units = max(3, (h / 20).toInt())
                val uh = (h - 8) / units
                for (i in 0 until units) {
                    val top = tl.y + 4 + i * uh
                    drawRoundRect(stroke, Offset(tl.x + 5, top + 1.5f), Size(max(1f, w - 10), max(1f, uh - 3)), CornerRadius(1.5f), style = Stroke(1f))
                    drawCircle(k.green.vivid, 2f, Offset(tl.x + w - 12, top + uh / 2))
                }
            }
            "label" -> {}
            "tv", "whiteboard" -> drawRect(if (it.type == "tv") k.ink else stroke, tl, sz)
            "restroom", "kitchen" -> box(hue?.soft ?: k.surfaceSunken, stroke, 6f, 2f)
            else -> box(fill, stroke, if (it.type == "sofa") 10f else 4f)
        }
        val text = it.label?.takeIf { l -> l.isNotBlank() }
        if (text != null) {
            val fontPx = if (it.type == "label") (h * 0.55f).coerceIn(12f, 64f) else 18f
            val layout = measurer.measure(
                text,
                TextStyle(fontSize = fontPx.toSp(), color = if (it.type == "label") hue?.ink ?: k.ink else labelColor, textAlign = TextAlign.Center, fontWeight = FontWeight.Medium),
                constraints = Constraints(maxWidth = max(1, w.toInt())),
                maxLines = 2,
                density = this,
            )
            // The middle of an L-shaped room may be outside it: its name goes by the top-left corner.
            val corner = corners.takeIf { c -> c.size > 2 }?.minByOrNull { c -> c.x + c.y }
            drawText(layout, topLeft = corner?.let { c -> Offset(c.x + 12, c.y + 12) } ?: Offset(-layout.size.width / 2f, -layout.size.height / 2f))
        }
    }
}
