package com.kairso.app.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.kairso.app.R
import kotlinx.coroutines.launch
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.temporal.ChronoUnit
import java.time.temporal.TemporalAdjusters

/** Zoom levels and width of one day, as in web/components/project/Gantt.tsx. */
enum class GanttZoom(val dpPerDay: Float, val label: Int) {
    Day(44f, R.string.gantt_day), Week(16f, R.string.gantt_week), Month(6f, R.string.gantt_month),
    Quarter(2.2f, R.string.gantt_quarter), Year(0.6f, R.string.gantt_year),
}

data class GanttBar(val start: LocalDate, val end: LocalDate, val color: Color, val label: String = "")

/** One line of the chart: a title (with optional code and status dot) and its bars. */
data class GanttRow(val id: String, val title: String, val code: String? = null, val dot: Color? = null, val bars: List<GanttBar>, val onClick: () -> Unit)

private data class HeaderCell(val label: String, val days: Long)

private fun buildHeader(origin: LocalDate, days: Long, zoom: GanttZoom, monthLabel: (Int, Int) -> String): Pair<List<HeaderCell>, List<HeaderCell>> {
    val top = mutableListOf<HeaderCell>()
    val bottom = mutableListOf<HeaderCell>()
    val yearly = zoom == GanttZoom.Quarter || zoom == GanttZoom.Year
    var i = 0L
    while (i < days) {
        val d = origin.plusDays(i)
        val next = if (yearly) LocalDate.of(d.year + 1, 1, 1) else d.withDayOfMonth(1).plusMonths(1)
        val tl = ChronoUnit.DAYS.between(d, next).coerceIn(1, days - i)
        top += HeaderCell(if (yearly) "${d.year}" else monthLabel(d.monthValue, d.year), tl)
        var j = 0L
        while (j < tl) {
            val b = d.plusDays(j)
            val toNextMonth = ChronoUnit.DAYS.between(b, b.withDayOfMonth(1).plusMonths(1))
            val (step, label) = when (zoom) {
                GanttZoom.Day -> 1L to "${b.dayOfMonth}"
                GanttZoom.Week -> minOf(tl - j, 7L - (b.dayOfWeek.value - 1)) to "${b.dayOfMonth}"
                GanttZoom.Month -> minOf(tl - j, toNextMonth) to "T${b.monthValue}"
                GanttZoom.Quarter -> {
                    val q = (b.monthValue - 1) / 3
                    minOf(tl - j, ChronoUnit.DAYS.between(b, LocalDate.of(b.year, q * 3 + 1, 1).plusMonths(3))) to "Q${q + 1}"
                }
                else -> minOf(tl - j, toNextMonth) to "${b.monthValue}"
            }
            val s = maxOf(1L, step)
            bottom += HeaderCell(label, s)
            j += s
        }
        i += tl
    }
    return top to bottom
}

/**
 * Gantt chart for phones: the time scale scrolls sideways, rows scroll down, and each
 * row shows its title right above its bar (no fixed label column eating the width).
 */
@Composable
fun Gantt(rows: List<GanttRow>, modifier: Modifier = Modifier, defaultZoom: GanttZoom = GanttZoom.Week, banner: (@Composable () -> Unit)? = null, empty: @Composable () -> Unit) {
    var zoom by rememberSaveable { mutableStateOf(defaultZoom) }
    val hScroll = rememberScrollState()
    val scope = rememberCoroutineScope()
    val density = LocalDensity.current
    val today = LocalDate.now()
    val monthLabelTemplate = stringResource(R.string.gantt_month_label)

    val px = zoom.dpPerDay
    // Screen width in days, so the scale always fills the screen (the year view was a sliver).
    val screenDays = (androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp / px).toLong() + 1
    val (origin, days) = remember(rows, zoom, screenDays) {
        val all = rows.flatMap { r -> r.bars.flatMap { listOf(it.start, it.end) } } + today
        val min = all.min()
        val max = all.max()
        // Start on a whole month / quarter / year so the first header cell isn't a clipped sliver.
        val (o, end) = when (zoom) {
            GanttZoom.Day -> min.minusDays(7).withDayOfMonth(1) to max.plusDays(21)
            GanttZoom.Week -> min.minusDays(7).withDayOfMonth(1) to max.plusDays(42)
            GanttZoom.Month -> min.withDayOfMonth(1).minusMonths(1) to max.withDayOfMonth(1).plusMonths(4)
            GanttZoom.Quarter -> LocalDate.of(min.year, (min.monthValue - 1) / 3 * 3 + 1, 1) to LocalDate.of(max.year, (max.monthValue - 1) / 3 * 3 + 1, 1).plusMonths(6)
            GanttZoom.Year -> LocalDate.of(min.year, 1, 1) to LocalDate.of(max.year + 2, 1, 1)
        }
        o to maxOf(30L, ChronoUnit.DAYS.between(o, end), screenDays)
    }
    val header = remember(origin, days, zoom, monthLabelTemplate) { buildHeader(origin, days, zoom) { m, y -> monthLabelTemplate.format(m, y) } }
    val width = (days * px).dp
    fun x(d: LocalDate): Dp = (ChronoUnit.DAYS.between(origin, d) * px).dp
    val todayX = x(today) + (px / 2).dp

    val listState = rememberLazyListState()
    // "Today" also scrolls down to the first row still running today, so the screen isn't empty.
    val targetRow = remember(rows, today) { rows.indexOfFirst { r -> r.bars.any { !it.end.isBefore(today) } }.let { if (it < 0) rows.lastIndex else it }.coerceAtLeast(0) }
    fun scrollToToday(animated: Boolean) = scope.launch {
        val target = with(density) { (todayX - 120.dp).toPx() }.toInt().coerceAtLeast(0)
        if (animated) {
            launch { hScroll.animateScrollTo(target) }
            if (rows.isNotEmpty()) listState.animateScrollToItem(targetRow)
        } else {
            hScroll.scrollTo(target)
            if (rows.isNotEmpty()) listState.scrollToItem(targetRow)
        }
    }
    LaunchedEffect(zoom, origin) { scrollToToday(false) }

    Column(modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            // Compact segmented control: Material's SegmentedButton padding cut "Tháng" to "Thán".
            Row(
                Modifier.weight(1f).height(34.dp).clip(RoundedCornerShape(17.dp))
                    .background(MaterialTheme.colorScheme.surfaceContainerHigh).padding(3.dp),
            ) {
                GanttZoom.entries.forEach { z ->
                    val on = zoom == z
                    Box(
                        Modifier.weight(1f).fillMaxHeight().clip(RoundedCornerShape(14.dp))
                            .background(if (on) MaterialTheme.colorScheme.surface else Color.Transparent)
                            .clickable { zoom = z },
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            stringResource(z.label), maxLines = 1, softWrap = false, fontSize = 12.sp,
                            fontWeight = if (on) FontWeight.SemiBold else FontWeight.Normal,
                            color = if (on) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
            TextButton(onClick = { scrollToToday(true) }) { Text(stringResource(R.string.gantt_today)) }
        }
        banner?.invoke()
        if (rows.isEmpty()) {
            empty()
            return@Column
        }
        Box(Modifier.fillMaxSize().horizontalScroll(hScroll)) {
            Column(Modifier.width(width)) {
                // Two-level time scale.
                Column(Modifier.background(MaterialTheme.colorScheme.surfaceContainer)) {
                    Row(Modifier.height(24.dp)) {
                        header.first.forEach { c ->
                            Text(
                                c.label, Modifier.width((c.days * px).dp).padding(horizontal = 6.dp, vertical = 4.dp),
                                style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Clip,
                            )
                        }
                    }
                    Row(Modifier.height(22.dp)) {
                        header.second.forEach { c ->
                            val w = (c.days * px).dp
                            Text(
                                if (w >= 14.dp) c.label else "", Modifier.width(w).padding(top = 3.dp),
                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp), color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1, textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                            )
                        }
                    }
                    HorizontalDivider()
                }
                Box(Modifier.fillMaxSize()) {
                    LazyColumn(Modifier.width(width).fillMaxHeight(), state = listState) {
                        items(rows, key = { it.id }) { r -> GanttRowView(r, origin, px) }
                    }
                    Box(Modifier.offset(x = todayX).width(1.5.dp).fillMaxHeight().background(MaterialTheme.colorScheme.primary))
                }
            }
        }
    }
}

@Composable
private fun GanttRowView(r: GanttRow, origin: LocalDate, px: Float) {
    fun x(d: LocalDate): Dp = (ChronoUnit.DAYS.between(origin, d) * px).dp
    val first = r.bars.minOf { it.start }
    Column(Modifier.fillMaxWidth().clickable(onClick = r.onClick).padding(vertical = 6.dp)) {
        Row(Modifier.offset(x = x(first)).widthIn(max = 280.dp), verticalAlignment = Alignment.CenterVertically) {
            if (r.dot != null) {
                Box(Modifier.size(8.dp).clip(CircleShape).background(r.dot))
                Spacer(Modifier.width(6.dp))
            }
            if (r.code != null) {
                Text(r.code, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
                Spacer(Modifier.width(6.dp))
            }
            Text(r.title, style = MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        Box(Modifier.fillMaxWidth().height(20.dp).padding(top = 4.dp)) {
            r.bars.forEach { b ->
                val w = maxOf(6.dp, ((ChronoUnit.DAYS.between(b.start, b.end) + 1) * px).dp)
                Box(
                    Modifier.offset(x = x(b.start)).width(w).height(16.dp).clip(RoundedCornerShape(4.dp)).background(b.color),
                    contentAlignment = Alignment.CenterStart,
                ) {
                    if (w > 60.dp && b.label.isNotEmpty()) {
                        Text(b.label, Modifier.padding(horizontal = 6.dp), color = Color.White, fontSize = 10.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
            }
        }
    }
}
