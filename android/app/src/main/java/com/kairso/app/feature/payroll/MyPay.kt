package com.kairso.app.feature.payroll

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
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
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import com.kairso.app.R
import com.kairso.app.data.api.generated.BankAccountResponse
import com.kairso.app.data.api.generated.MyPayResponse
import com.kairso.app.data.api.generated.SaveBankAccountRequest
import com.kairso.app.data.readPicked
import com.kairso.app.data.realtime.Topic
import com.kairso.app.data.upload
import com.kairso.app.domain.fmtNumber
import com.kairso.app.domain.formatMoney
import com.kairso.app.feature.analytics.MonthSwitcher
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.ErrorState
import com.kairso.app.ui.components.FormDialog
import com.kairso.app.ui.components.FormField
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.theme.K
import java.time.YearMonth

private fun vnd(n: Long?) = formatMoney(n, "VND", 0)

/** Stands in for an amount until the user asks to see it. */
private const val HIDDEN = "••••••"

/** [top], then the user's own pay of a month and the bank accounts it goes to, when the workspace uses payroll. */
@Composable
fun MyPayList(modifier: Modifier = Modifier, top: LazyListScope.() -> Unit) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    if (!ws.payrollOn) {
        LazyColumn(modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) { top() }
        return
    }
    val actions = rememberActions()
    val ctx = LocalContext.current
    var monthKey by rememberSaveable { mutableStateOf(YearMonth.now().toString()) }
    val pay = rememberQuery(ws.id, monthKey, topics = setOf(Topic.PAYROLL)) { app.api.myPayOfAMonth(ws.id, monthKey) }
    val accounts = rememberQuery(ws.id, topics = setOf(Topic.PAYROLL)) { app.api.myBankAccounts(ws.id) }
    var editing by remember { mutableStateOf<BankAccountResponse?>(null) }
    var deleting by remember { mutableStateOf<BankAccountResponse?>(null) }
    // Hidden each time the screen opens, and again when the app leaves the foreground.
    var amountsShown by remember { mutableStateOf(false) }
    LifecycleEventEffect(Lifecycle.Event.ON_STOP) { amountsShown = false }
    LazyColumn(modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        top()
        item { SectionHeader(stringResource(R.string.payroll_title)) }
        item { MonthSwitcher(YearMonth.parse(monthKey)) { monthKey = it.toString() } }
        item {
            // As tall as the pay card, so that changing the month doesn't make the page jump.
            Box(Modifier.fillMaxWidth().heightIn(min = 280.dp)) {
                val p = pay.data
                when {
                    p != null -> PayCard(p, amountsShown) { amountsShown = !amountsShown }
                    pay.error != null -> ErrorState(pay.error, onRetry = { pay.refresh() })
                    else -> CircularProgressIndicator(Modifier.align(Alignment.Center).size(28.dp), strokeWidth = 2.dp)
                }
            }
        }
        item {
            SectionHeader(stringResource(R.string.bank_accounts)) {
                TextButton(onClick = { editing = BankAccountResponse(isPrimary = accounts.data.isNullOrEmpty()) }) { Text(stringResource(R.string.bank_add)) }
            }
            Text(
                stringResource(if (accounts.data?.isEmpty() == true) R.string.bank_empty else R.string.bank_hint),
                Modifier.padding(horizontal = 20.dp).padding(bottom = 8.dp), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint,
            )
        }
        items(accounts.data.orEmpty(), key = { it.id.orEmpty() }) { a ->
            KCard(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                BankAccountRow(a, onClick = { editing = a }) {
                    BankQrButton(a)
                    IconButton(onClick = { deleting = a }) { Icon(Solar.Trash, stringResource(R.string.common_delete), tint = K.colors.inkFaint) }
                }
            }
        }
    }
    editing?.let { a ->
        // The only account, or the current primary, stays primary until another one takes over.
        val locked = a.isPrimary == true
        var primary by remember(a) { mutableStateOf(locked) }
        var qr by remember(a) { mutableStateOf<QrChoice>(QrChoice.Keep) }
        FormDialog(
            stringResource(if (a.id == null) R.string.bank_add else R.string.common_edit),
            listOf(
                FormField("bank", stringResource(R.string.bank_name), a.bankName.orEmpty(), required = true),
                FormField("number", stringResource(R.string.bank_number), a.accountNumber.orEmpty(), required = true, keyboard = KeyboardType.Ascii),
                FormField("holder", stringResource(R.string.bank_holder), a.accountHolder.orEmpty(), required = true),
                FormField("branch", stringResource(R.string.bank_branch), a.branch.orEmpty()),
            ),
            onDismiss = { editing = null },
            extra = {
                BankQrField(a.qrUrl, qr) { qr = it }
                if (!locked) Row(verticalAlignment = Alignment.CenterVertically) {
                    Checkbox(primary, onCheckedChange = { primary = it })
                    Text(stringResource(R.string.bank_make_primary))
                }
            },
        ) { v ->
            actions.run {
                val url = when (val c = qr) {
                    QrChoice.Keep -> null
                    QrChoice.Remove -> ""
                    is QrChoice.New -> app.upload(readPicked(ctx, c.uri), "bank_qr").fileUrl
                }
                val body = SaveBankAccountRequest(accountHolder = v["holder"], accountNumber = v["number"], bankName = v["bank"], branch = v["branch"], isPrimary = primary, qrUrl = url)
                if (a.id == null) app.api.addABankAccountOfMine(ws.id, body) else app.api.changeABankAccountOfMine(ws.id, a.id, body)
                accounts.refresh()
            }
        }
    }
    deleting?.let { a ->
        ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { deleting = null }, onConfirm = {
            actions.run { app.api.removeABankAccountOfMine(ws.id, a.id.orEmpty()); accounts.refresh() }
        })
    }
}

@Composable
fun BankAccountRow(a: BankAccountResponse, onClick: (() -> Unit)? = null, trailing: @Composable () -> Unit) {
    ListRow(
        "${a.bankName.orEmpty()} ${a.accountNumber.orEmpty()}",
        subtitle = listOf(a.accountHolder, a.branch).filterNot { it.isNullOrBlank() }.joinToString(" · "),
        below = if (a.isPrimary == true) ({ Pill(stringResource(R.string.bank_primary), K.colors.green) }) else null,
        trailing = { Row(verticalAlignment = Alignment.CenterVertically) { trailing() } }, titleMaxLines = 2, onClick = onClick,
    )
}

@Composable
private fun PayCard(p: MyPayResponse, shown: Boolean, onToggle: () -> Unit) {
    val pay = p.pay
    fun money(n: Long?) = if (shown) vnd(n) else HIDDEN
    KCard(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), PaddingValues(16.dp)) {
        if (pay?.salary == null) {
            Text(stringResource(R.string.payroll_no_salary), color = K.colors.inkFaint)
            Line(stringResource(R.string.payroll_hours), fmtNumber(pay?.hours) + "h")
            return@KCard
        }
        Text(stringResource(R.string.payroll_net), style = MaterialTheme.typography.bodyMedium, color = K.colors.inkFaint)
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(money(pay.net), style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
            IconButton(onClick = onToggle) {
                Icon(if (shown) Solar.EyeClosed else Solar.Eye, stringResource(if (shown) R.string.payroll_hide else R.string.payroll_show), tint = K.colors.inkMuted)
            }
        }
        Line(stringResource(R.string.payroll_salary), money(pay.salary))
        Line(stringResource(R.string.payroll_hours), "${fmtNumber(pay.hours)} / ${fmtNumber(p.settings?.standardHours)}h")
        Line(stringResource(R.string.payroll_hourly_pay), money(pay.hourlyPay))
        Line(stringResource(R.string.payroll_kpi), "${fmtNumber(pay.kpi)} / ${fmtNumber(p.settings?.standardKpi)}%")
        Line(stringResource(R.string.payroll_gross), money(pay.gross))
        Line(stringResource(R.string.payroll_tax, fmtNumber(p.settings?.taxPercent, 2) + "%"), "−" + money((pay.gross ?: 0) - (pay.net ?: 0)))
        val notes = listOfNotNull(
            if (pay.kpiAdjusted == true) stringResource(R.string.payroll_kpi_adjusted, fmtNumber(pay.realKpi) + "%") else null,
            if (pay.kpiClosed != true) stringResource(R.string.payroll_provisional) else null,
        )
        notes.forEach { Text(it, Modifier.padding(top = 8.dp), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint) }
    }
}

@Composable
private fun Line(label: String, value: String) {
    Row(Modifier.fillMaxWidth().padding(top = 10.dp), horizontalArrangement = Arrangement.SpaceBetween) {
        Text(label, color = K.colors.inkMuted)
        Text(value, fontWeight = FontWeight.Medium)
    }
}
