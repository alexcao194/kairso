package com.kairso.app.feature.analytics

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
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.api.generated.KPISheetResponse
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.fmtNumber
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PrimaryButton
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.components.shareBytes
import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.K
import java.time.YearMonth
import kotlin.math.abs

private val ROLES = listOf(
    "performer" to R.string.kpi_role_performer,
    "controller" to R.string.kpi_role_controller,
    "approver" to R.string.kpi_role_approver,
)

private fun KPISheetResponse.signature(role: String) = signatures.orEmpty().firstOrNull { it.role == role }

/** Who signed as [role], or who should. */
private fun KPISheetResponse.signer(role: String): String? = signature(role)?.name ?: when (role) {
    "performer" -> memberName
    "controller" -> controller?.name
    else -> approver?.name
}

@Composable
private fun SheetStatus(s: KPISheetResponse) {
    val (label, hue) = when {
        s.canSign == true -> R.string.kpi_sheet_waiting_you to K.colors.violet
        s.status == "completed" -> R.string.kpi_sheet_completed to K.colors.green
        s.nextRole == "controller" && s.status == "in_progress" -> R.string.kpi_sheet_waiting_controller to K.colors.orange
        s.nextRole == "approver" && s.status == "in_progress" -> R.string.kpi_sheet_waiting_approver to K.colors.orange
        s.status == "in_progress" -> R.string.kpi_sheet_in_progress to K.colors.orange
        else -> R.string.kpi_sheet_unsigned to K.colors.blue
    }
    Pill(stringResource(label), hue)
}

/** The month's sheets the user may see: their own, those they sign, or everyone's for managers. */
@Composable
internal fun KpiSheetsTab(month: YearMonth, onMonth: (YearMonth) -> Unit) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val sheets = rememberQuery(ws.id, month, topics = setOf(Topic.PERFORMANCE)) { app.api.listKpiSheets(ws.id, month.toString()) }
    Column(Modifier.fillMaxSize()) {
        MonthSwitcher(month, onMonth)
        QueryContent(sheets) { all ->
            if (all.isEmpty()) EmptyState(stringResource(R.string.analytics_no_data))
            else LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
                items(all.sortedWith(compareBy({ it.canSign != true }, { it.memberName })), key = { it.memberId.orEmpty() }) { s ->
                    KCard(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                        ListRow(
                            s.memberName.orEmpty(),
                            leading = { Avatar(s.memberName, url = s.memberAvatar, size = 32.dp, profileId = s.memberId) },
                            trailing = { Text(fmtNumber(s.totalKpi) + "%", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold, color = K.colors.accentInk) },
                            below = { SheetStatus(s) },
                            onClick = { nav.go("kpi-sheet/${s.memberId}?month=$month") },
                        )
                    }
                }
            }
        }
    }
}

/** One member's KPI sheet: criteria, signatures and PDF export. */
@Composable
fun KpiSheetScreen(memberId: String, initialMonth: String) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val ctx = LocalContext.current
    val kpiFile = stringResource(R.string.file_kpi)
    val actions = rememberActions()
    var monthKey by rememberSaveable { mutableStateOf(runCatching { YearMonth.parse(initialMonth) }.getOrDefault(YearMonth.now()).toString()) }
    val month = YearMonth.parse(monthKey)
    val sheet = rememberQuery(ws.id, memberId, monthKey, topics = setOf(Topic.PERFORMANCE)) { app.api.getKpiSheet(ws.id, memberId, monthKey) }
    var signing by remember { mutableStateOf<String?>(null) }
    var removing by remember { mutableStateOf<String?>(null) }
    Scaffold(
        topBar = {
            KTopBar(sheet.data?.memberName ?: stringResource(R.string.kpi_sheet_title), subtitle = stringResource(R.string.kpi_sheet_title), onBack = { nav.back() }, actions = {
                IconButton(onClick = {
                    actions.run { shareBytes(ctx, app.api.exportKpiPdf(ws.id, monthKey, memberId), "$kpiFile-${sheet.data?.memberAlias ?: memberId}-$monthKey.pdf", "application/pdf") }
                }, enabled = !actions.busy && sheet.data != null) { Icon(Solar.Download, stringResource(R.string.common_export_pdf)) }
            })
        },
        containerColor = K.colors.bg,
    ) { pad ->
        Column(Modifier.padding(pad).fillMaxSize()) {
            MonthSwitcher(month) { monthKey = it.toString() }
            QueryContent(sheet) { s ->
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
                    item {
                        KCard(Modifier.padding(horizontal = 16.dp)) {
                            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(stringResource(R.string.kpi_total), style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
                                    Text(fmtNumber(s.totalKpi) + "%", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold, color = K.colors.accentInk)
                                }
                                SheetStatus(s)
                                if (s.frozen == true && abs((s.totalKpi ?: 0.0) - (s.liveTotalKpi ?: 0.0)) >= 0.05) {
                                    Text(stringResource(R.string.kpi_sheet_live_differs, fmtNumber(s.totalKpi), fmtNumber(s.liveTotalKpi)), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint)
                                }
                            }
                        }
                    }
                    items(s.groups.orEmpty(), key = { it.code.orEmpty() }) { g ->
                        SectionHeader(g.label.orEmpty())
                        KCard(Modifier.padding(horizontal = 16.dp)) {
                            g.rows.orEmpty().forEachIndexed { i, r ->
                                if (i > 0) KDivider()
                                ListRow(
                                    r.label.orEmpty(), titleMaxLines = 2,
                                    subtitle = (listOf(stringResource(R.string.kpi_sheet_weight, fmtNumber(r.weight))) + r.notes.orEmpty()).joinToString(" · "),
                                    trailing = { Mono(fmtNumber(r.result) + "%", color = K.colors.ink, size = 14) },
                                )
                            }
                        }
                    }
                    item {
                        SectionHeader(stringResource(R.string.kpi_sheet_signatures))
                        KCard(Modifier.padding(horizontal = 16.dp)) {
                            ROLES.forEachIndexed { i, (role, label) ->
                                if (i > 0) KDivider()
                                val sig = s.signature(role)
                                val who = s.signer(role)
                                ListRow(
                                    who ?: stringResource(R.string.kpi_sheet_not_configured),
                                    subtitle = stringResource(label) + " · " + when {
                                        sig != null -> stringResource(R.string.kpi_sheet_signed_on, fmtDate(sig.signedAt))
                                        who == null -> stringResource(R.string.kpi_sheet_configure_hint)
                                        else -> stringResource(R.string.kpi_sheet_unsigned)
                                    },
                                    leading = if (sig != null) ({ Icon(Solar.CheckCircle, null, tint = K.colors.green.vivid, modifier = Modifier.size(24.dp)) }) else null,
                                    trailing = if (s.canUnsign == role) ({
                                        TextButton(onClick = { removing = role }, enabled = !actions.busy) { Text(stringResource(R.string.sign_remove)) }
                                    }) else null,
                                )
                            }
                        }
                        val next = ROLES.firstOrNull { it.first == s.nextRole }
                        if (s.canSign == true && next != null) {
                            PrimaryButton(
                                stringResource(R.string.kpi_sheet_sign_as, stringResource(next.second).lowercase()),
                                onClick = { signing = next.first }, loading = actions.busy,
                                modifier = Modifier.fillMaxWidth().padding(16.dp),
                            )
                        }
                    }
                }
            }
        }
    }
    signing?.let { role ->
        ConfirmDialog(
            stringResource(if (sheet.data?.frozen == true) R.string.kpi_sheet_confirm_sign else R.string.kpi_sheet_confirm_freeze),
            title = stringResource(R.string.kpi_sheet_title), confirmLabel = stringResource(R.string.kpi_sheet_sign), danger = false,
            onDismiss = { signing = null },
            // Someone else may have signed first: show the current state after a refusal too.
            onConfirm = { actions.run(onError = { sheet.refresh() }) { app.api.signKpiSheet(ws.id, memberId, role, monthKey); sheet.refresh() } },
        )
    }
    removing?.let { role ->
        ConfirmDialog(
            stringResource(R.string.kpi_sheet_confirm_unsign), confirmLabel = stringResource(R.string.sign_remove),
            onDismiss = { removing = null },
            onConfirm = { actions.run(onError = { sheet.refresh() }) { app.api.unsignKpiSheet(ws.id, memberId, role, monthKey); sheet.refresh() } },
        )
    }
}
