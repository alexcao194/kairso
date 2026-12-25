package com.kairso.app.feature.quotes

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.background
import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.components.KFab
import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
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
import com.kairso.app.R
import com.kairso.app.data.allModules
import com.kairso.app.data.allProjects
import com.kairso.app.data.api.generated.CreateQuoteRequest
import com.kairso.app.data.api.generated.CustomerRequest
import com.kairso.app.data.api.generated.CustomerResponse
import com.kairso.app.data.api.generated.QuoteItemRequest
import com.kairso.app.data.api.generated.QuoteItemResponse
import com.kairso.app.data.api.generated.QuoteResponse
import com.kairso.app.data.api.generated.SetQuoteStatusRequest
import com.kairso.app.data.api.generated.UpdateQuoteRequest
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.fmtNumber
import com.kairso.app.domain.formatMoney
import com.kairso.app.domain.fromMinor
import com.kairso.app.domain.parseDate
import com.kairso.app.domain.parseDecimal
import com.kairso.app.domain.quoteStatusHue
import com.kairso.app.domain.quoteStatusRes
import com.kairso.app.domain.relativeTime
import com.kairso.app.domain.toMinor
import com.kairso.app.ui.components.ChipRow
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.DateField
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.FormDialog
import com.kairso.app.ui.components.FormField
import com.kairso.app.ui.components.KCard
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Mono
import com.kairso.app.ui.components.OptionsSheet
import com.kairso.app.ui.components.Page
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.PropertyRow
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.SectionHeader
import com.kairso.app.ui.components.SheetOption
import com.kairso.app.ui.components.loadMoreItem
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberPaged
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.components.shareBytes
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.K

private val QUOTE_STATUSES = listOf("draft", "sent", "accepted", "rejected", "expired", "cancelled")

@Composable
fun QuotesScreen() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    var status by rememberSaveable { mutableStateOf<String?>(null) }
    var creating by remember { mutableStateOf(false) }
    val list = rememberPaged(ws.id, status, topics = setOf(Topic.QUOTES)) { page ->
        app.api.listQuotes(ws.id, status = status, limit = 30, page = page).let { Page(it.items.orEmpty(), it.hasMore == true) }
    }
    Scaffold(
        topBar = { KTopBar(stringResource(R.string.quotes_title), onBack = { nav.back() }) },
        floatingActionButton = { KFab(stringResource(R.string.quotes_new)) { creating = true } },
        containerColor = K.colors.bg,
    ) { pad ->
        PullToRefreshBox(isRefreshing = list.loading && list.items.isNotEmpty(), onRefresh = { list.refresh() }, modifier = Modifier.padding(pad)) {
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp)) {
                item {
                    ChipRow(listOf<String?>(null) + QUOTE_STATUSES, status, label = { if (it == null) stringResource(R.string.common_all) else stringResource(quoteStatusRes(it)) }, onSelect = { status = it })
                }
                if (list.items.isEmpty() && !list.loading) item { EmptyState(stringResource(R.string.quotes_empty), icon = Solar.Bill) }
                items(list.items, key = { it.id.orEmpty() }) { q ->
                    Column(Modifier.fillMaxWidth().clickable { nav.quote(q.id.orEmpty()) }.padding(horizontal = 16.dp, vertical = 12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            Mono(q.number.orEmpty())
                            if ((q.version ?: 1) > 1) Mono("v${q.version}")
                            Spacer(Modifier.weight(1f))
                            Pill(stringResource(quoteStatusRes(q.status)), quoteStatusHue(K.colors, q.status), dot = true)
                        }
                        Text(q.title ?: q.moduleName.orEmpty(), style = MaterialTheme.typography.bodyLarge, maxLines = 2)
                        Row {
                            Text(listOfNotNull(q.customerName, q.projectName, fmtDate(q.issueDate)).joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint, modifier = Modifier.weight(1f))
                            Text(formatMoney(q.grandTotal, q.currency, q.minorUnits), fontWeight = FontWeight.SemiBold)
                        }
                    }
                    KDivider()
                }
                loadMoreItem(list)
            }
        }
    }
    if (creating) NewQuoteFlow(onDismiss = { creating = false }) { creating = false; nav.quote(it) }
}

/** Pick project → module → customer, then create a draft from the module's tasks. */
@Composable
private fun NewQuoteFlow(onDismiss: () -> Unit, onCreated: (String) -> Unit) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val actions = rememberActions()
    var projectId by remember { mutableStateOf<String?>(null) }
    var moduleId by remember { mutableStateOf<String?>(null) }
    val projects = rememberQuery(ws.id) { app.api.allProjects(ws.id) }
    val modules = rememberQuery(projectId) { projectId?.let { app.api.allModules(it) }.orEmpty() }
    val customers = rememberQuery(ws.id, topics = setOf(Topic.QUOTES)) { app.api.listCustomers(ws.id) }
    // The sheet closes itself right after a pick; closing this flow then cancelled the createQuote call
    // still running in its scope, so nothing happened. Stay composed (with a spinner) until it's done.
    var creating by remember { mutableStateOf(false) }
    when {
        creating -> androidx.compose.ui.window.Dialog(onDismissRequest = {}) {
            Box(Modifier.size(96.dp).clip(RoundedCornerShape(16.dp)).background(K.colors.surface), contentAlignment = Alignment.Center) {
                androidx.compose.material3.CircularProgressIndicator()
            }
        }
        projectId == null -> OptionsSheet(
            stringResource(R.string.meeting_project),
            projects.data.orEmpty().map { SheetOption(it.id.orEmpty(), it.name.orEmpty()) },
            onDismiss = { if (projectId == null) onDismiss() },
        ) { projectId = it }
        moduleId == null -> OptionsSheet(
            stringResource(R.string.quote_module),
            // A quote belongs to a module: say so instead of an empty sheet with nowhere to go.
            if (modules.data != null && modules.data.orEmpty().isEmpty()) listOf(SheetOption("", stringResource(R.string.quote_no_modules)))
            else modules.data.orEmpty().map { SheetOption(it.id.orEmpty(), it.name.orEmpty()) },
            onDismiss = { if (moduleId == null && projectId != null) projectId = null },
        ) { if (it.isEmpty()) projectId = null else moduleId = it }
        else -> OptionsSheet(
            stringResource(R.string.quote_customer),
            listOf(SheetOption<String?>(null, stringResource(R.string.common_none))) + customers.data.orEmpty().map { SheetOption<String?>(it.id, it.name.orEmpty()) },
            onDismiss = { if (!creating) moduleId = null },
        ) { customerId ->
            creating = true
            actions.run(onError = { creating = false }) {
                val q = app.api.createQuote(ws.id, CreateQuoteRequest(customerId = customerId, moduleId = moduleId))
                app.realtime.invalidate(Topic.QUOTES)
                onCreated(q.id.orEmpty())
            }
        }
    }
}

private fun QuoteItemResponse.toRequest() = QuoteItemRequest(
    description = description, discountPercent = discountPercent, name = name, quantity = quantity, unit = unit, unitPrice = unitPrice,
)

@Composable
fun QuoteDetailScreen(quoteId: String) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val ctx = LocalContext.current
    val quoteFile = stringResource(R.string.file_quote)
    val actions = rememberActions()
    val quote = rememberQuery(quoteId, topics = setOf(Topic.QUOTES)) { app.api.getQuote(ws.id, quoteId) }
    var menu by remember { mutableStateOf(false) }
    var editingItem by remember { mutableStateOf<Int?>(null) }
    var editingInfo by remember { mutableStateOf(false) }
    var confirmDelete by remember { mutableStateOf(false) }

    fun save(q: QuoteResponse, items: List<QuoteItemRequest>? = null, block: UpdateQuoteRequest.() -> UpdateQuoteRequest = { this }) = actions.run {
        val base = UpdateQuoteRequest(
            currency = q.currency, customerId = q.customerId, discountAmount = q.discountAmount, discountPercent = q.discountPercent,
            discountType = q.discountType, issueDate = q.issueDate, items = items ?: q.items.orEmpty().map { it.toRequest() }, language = q.language,
            notes = q.notes, terms = q.terms, title = q.title, validUntil = q.validUntil, vatRate = q.vatRate,
        )
        quote.set(app.api.updateQuote(ws.id, quoteId, base.block()))
    }

    Scaffold(
        topBar = {
            KTopBar(
                quote.data?.number ?: stringResource(R.string.quotes_title), subtitle = quote.data?.title, onBack = { nav.back() },
                actions = {
                    val q = quote.data
                    if (q != null) {
                        IconButton(onClick = { menu = true }) { Icon(Solar.MenuDots, stringResource(R.string.common_more)) }
                        DropdownMenu(menu, { menu = false }) {
                            fun item(label: Int, danger: Boolean = false, block: suspend () -> Unit) = @Composable {
                                DropdownMenuItem(text = { Text(stringResource(label), color = if (danger) K.colors.danger else K.colors.ink) }, onClick = { menu = false; actions.run { block() } })
                            }
                            if (q.status == "draft") item(R.string.quote_send) { quote.set(app.api.sendQuote(ws.id, quoteId)) }()
                            if (q.status == "sent") {
                                item(R.string.quote_accept) { quote.set(app.api.setQuoteStatus(ws.id, quoteId, SetQuoteStatusRequest("accepted"))) }()
                                item(R.string.quote_reject) { quote.set(app.api.setQuoteStatus(ws.id, quoteId, SetQuoteStatusRequest("rejected"))) }()
                            }
                            val signed = q.signatures.orEmpty().any { it.role == "preparer" }
                            if (signed) item(R.string.sign_remove) { quote.set(app.api.unsignQuote(ws.id, quoteId, "preparer")) }()
                            else item(R.string.sign_preparer) { quote.set(app.api.signQuote(ws.id, quoteId, "preparer")) }()
                            item(R.string.common_export_pdf) { shareBytes(ctx, app.api.exportQuotePdf(ws.id, quoteId), "${q.number ?: quoteFile}.pdf", "application/pdf") }()
                            item(R.string.common_export_excel) {
                                shareBytes(ctx, app.api.exportQuote(ws.id, quoteId), "${q.number ?: quoteFile}.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
                            }()
                            item(R.string.quote_duplicate) { nav.quote(app.api.duplicateQuote(ws.id, quoteId).id.orEmpty()) }()
                            if (q.status != "draft") item(R.string.quote_new_version) { nav.quote(app.api.createQuoteVersion(ws.id, quoteId).id.orEmpty()) }()
                            if (q.status == "draft") DropdownMenuItem(
                                text = { Text(stringResource(R.string.common_delete), color = K.colors.danger) },
                                onClick = { menu = false; confirmDelete = true },
                            )
                        }
                    }
                },
            )
        },
        containerColor = K.colors.bg,
    ) { pad ->
        QueryContent(quote, Modifier.padding(pad)) { q ->
            val editable = q.editable == true
            LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
                item {
                    KCard(Modifier.padding(16.dp)) {
                        Row(Modifier.padding(14.dp), verticalAlignment = Alignment.CenterVertically) {
                            Column(Modifier.weight(1f)) {
                                Text(q.title ?: q.moduleName.orEmpty(), style = MaterialTheme.typography.titleMedium)
                                Text(listOfNotNull(q.projectName, q.moduleName).joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint)
                            }
                            Pill(stringResource(quoteStatusRes(q.status)), quoteStatusHue(K.colors, q.status), dot = true)
                        }
                        KDivider()
                        PropertyRow(stringResource(R.string.quote_customer)) { Text(q.customer?.name ?: "—") }
                        PropertyRow(stringResource(R.string.quote_issue_date)) { Mono(fmtDate(q.issueDate), color = K.colors.ink, size = 14) }
                        PropertyRow(stringResource(R.string.quote_valid_until)) { Mono(fmtDate(q.validUntil), color = K.colors.ink, size = 14) }
                        PropertyRow(stringResource(R.string.quote_currency)) { Text(q.currency.orEmpty()) }
                        if (editable) TextButton(onClick = { editingInfo = true }, modifier = Modifier.padding(horizontal = 8.dp)) {
                            Icon(Solar.Pen, null); Spacer(Modifier.width(4.dp)); Text(stringResource(R.string.common_edit))
                        }
                    }
                }
                item {
                    SectionHeader(stringResource(R.string.quote_items), count = q.items.orEmpty().size, action = {
                        if (editable) TextButton(onClick = { editingItem = -1 }) { Text(stringResource(R.string.quote_add_item)) }
                    })
                }
                items(q.items.orEmpty().withIndex().toList(), key = { it.value.id ?: "i${it.index}" }) { (i, it) ->
                    Column(
                        Modifier.fillMaxWidth().then(if (editable) Modifier.clickable { editingItem = i } else Modifier).padding(horizontal = 16.dp, vertical = 10.dp),
                    ) {
                        Row {
                            Text(it.name.orEmpty(), style = MaterialTheme.typography.bodyLarge, modifier = Modifier.weight(1f))
                            Text(formatMoney(it.lineTotal, q.currency, q.minorUnits), fontWeight = FontWeight.SemiBold)
                        }
                        Mono("${fmtNumber(it.quantity, 2)} ${it.unit.orEmpty()} × ${formatMoney(it.unitPrice, q.currency, q.minorUnits)}" + if ((it.discountPercent ?: 0.0) > 0) " · −${fmtNumber(it.discountPercent)}%" else "")
                        if (!it.description.isNullOrBlank()) Text(it.description, style = MaterialTheme.typography.bodySmall, color = K.colors.inkMuted)
                    }
                    KDivider()
                }
                item {
                    KCard(Modifier.padding(16.dp)) {
                        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            TotalRow(stringResource(R.string.quote_subtotal), formatMoney(q.subtotal, q.currency, q.minorUnits))
                            if ((q.discountTotal ?: 0) > 0) TotalRow(stringResource(R.string.quote_discount), "−" + formatMoney(q.discountTotal, q.currency, q.minorUnits))
                            TotalRow("${stringResource(R.string.quote_tax)} ${fmtNumber(q.vatRate)}%", formatMoney(q.taxTotal, q.currency, q.minorUnits))
                            HorizontalDivider(color = K.colors.border)
                            TotalRow(stringResource(R.string.quote_grand_total), formatMoney(q.grandTotal, q.currency, q.minorUnits), bold = true)
                            if (!q.amountInWords.isNullOrBlank()) Text(q.amountInWords, style = MaterialTheme.typography.bodySmall, color = K.colors.inkMuted)
                        }
                    }
                }
                if (!q.notes.isNullOrBlank() || !q.terms.isNullOrBlank()) item {
                    KCard(Modifier.padding(horizontal = 16.dp)) {
                        if (!q.notes.isNullOrBlank()) ListRow(stringResource(R.string.quote_notes), subtitle = q.notes, titleMaxLines = 1)
                        if (!q.terms.isNullOrBlank()) ListRow(stringResource(R.string.quote_terms), subtitle = q.terms)
                    }
                }
                if (q.signatures.orEmpty().isNotEmpty()) item {
                    SectionHeader(stringResource(R.string.meeting_signatures))
                    q.signatures.orEmpty().forEach { s ->
                        ListRow(stringResource(R.string.quote_signed_by, s.name.orEmpty()), subtitle = "${stringResource(if (s.role == "controller") R.string.sign_role_controller else R.string.sign_role_preparer)} · ${fmtDate(s.signedAt)}")
                    }
                }
                if (q.versions.orEmpty().size > 1) item {
                    SectionHeader(stringResource(R.string.quote_versions))
                    q.versions.orEmpty().forEach { v ->
                        ListRow(
                            "${v.number.orEmpty()} · v${v.version}", subtitle = formatMoney(v.grandTotal, v.currency, v.minorUnits),
                            trailing = { Pill(stringResource(quoteStatusRes(v.status)), quoteStatusHue(K.colors, v.status)) },
                            onClick = if (v.id != quoteId) ({ nav.quote(v.id.orEmpty()) }) else null,
                        )
                    }
                }
                if (q.events.orEmpty().isNotEmpty()) item {
                    SectionHeader(stringResource(R.string.quote_activity))
                    q.events.orEmpty().forEach { e -> ListRow(e.type.orEmpty(), subtitle = listOfNotNull(e.actorName, e.note, relativeTime(e.createdAt)).joinToString(" · ")) }
                }
            }
        }
    }
    val q = quote.data
    if (q != null) editingItem?.let { idx ->
        val existing = q.items.orEmpty().getOrNull(idx)
        val units = q.minorUnits
        var confirmRemove by remember { mutableStateOf(false) }
        FormDialog(
            stringResource(if (existing == null) R.string.quote_add_item else R.string.common_edit),
            listOf(
                FormField("name", stringResource(R.string.quote_item_name), existing?.name.orEmpty(), required = true),
                FormField("desc", stringResource(R.string.common_description), existing?.description.orEmpty(), multiline = true),
                FormField("qty", stringResource(R.string.quote_qty), existing?.quantity?.let { fmtNumber(it, 3) } ?: "1", keyboard = KeyboardType.Decimal),
                FormField("unit", stringResource(R.string.quote_unit), existing?.unit.orEmpty()),
                FormField("price", stringResource(R.string.quote_unit_price), existing?.unitPrice?.let { fmtNumber(fromMinor(it, units), units ?: 0) } ?: "", keyboard = KeyboardType.Decimal),
                FormField("disc", stringResource(R.string.quote_discount_pct), existing?.discountPercent?.let { fmtNumber(it) } ?: "0", keyboard = KeyboardType.Decimal),
            ),
            onDismiss = { editingItem = null },
            extra = { if (existing != null) TextButton(onClick = { confirmRemove = true }) { Text(stringResource(R.string.common_delete), color = K.colors.danger) } },
        ) { v ->
            val item = QuoteItemRequest(
                name = v["name"], description = v["desc"]?.ifBlank { null }, quantity = parseDecimal(v["qty"].orEmpty()) ?: 1.0,
                unit = v["unit"]?.ifBlank { null }, unitPrice = toMinor(parseDecimal(v["price"].orEmpty()) ?: 0.0, units),
                discountPercent = parseDecimal(v["disc"].orEmpty()),
            )
            val list = q.items.orEmpty().map { it.toRequest() }.toMutableList()
            if (existing == null) list += item else list[idx] = item
            save(q, list)
        }
        if (confirmRemove) ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { confirmRemove = false }, onConfirm = {
            save(q, q.items.orEmpty().map { it.toRequest() }.filterIndexed { i, _ -> i != idx })
            editingItem = null
        })
    }
    if (q != null && editingInfo) {
        var issue by remember { mutableStateOf(parseDate(q.issueDate)) }
        var valid by remember { mutableStateOf(parseDate(q.validUntil)) }
        var customerPick by remember { mutableStateOf(false) }
        var customerId by remember { mutableStateOf(q.customerId) }
        val customers = rememberQuery(ws.id) { app.api.listCustomers(ws.id) }
        FormDialog(
            stringResource(R.string.common_edit),
            listOf(
                FormField("title", stringResource(R.string.common_title), q.title.orEmpty()),
                FormField("vat", stringResource(R.string.quote_vat_rate), fmtNumber(q.vatRate), keyboard = KeyboardType.Decimal),
                FormField("disc", stringResource(R.string.quote_discount_pct), fmtNumber(q.discountPercent), keyboard = KeyboardType.Decimal),
                FormField("notes", stringResource(R.string.quote_notes), q.notes.orEmpty(), multiline = true),
                FormField("terms", stringResource(R.string.quote_terms), q.terms.orEmpty(), multiline = true),
            ),
            onDismiss = { editingInfo = false },
            extra = {
                PropertyRow(stringResource(R.string.quote_customer), onClick = { customerPick = true }) {
                    Text(customers.data.orEmpty().firstOrNull { it.id == customerId }?.name ?: q.customer?.name ?: "—")
                }
                DateField(stringResource(R.string.quote_issue_date), issue, { issue = it })
                DateField(stringResource(R.string.quote_valid_until), valid, { valid = it })
            },
        ) { v ->
            save(q) {
                copy(
                    title = v["title"]?.ifBlank { null }, vatRate = parseDecimal(v["vat"].orEmpty()), discountPercent = parseDecimal(v["disc"].orEmpty()),
                    discountType = if ((parseDecimal(v["disc"].orEmpty()) ?: 0.0) > 0) "percent" else discountType,
                    notes = v["notes"], terms = v["terms"], customerId = customerId, issueDate = issue?.toString(), validUntil = valid?.toString(),
                )
            }
        }
        if (customerPick) OptionsSheet(
            stringResource(R.string.quote_customer),
            customers.data.orEmpty().map { SheetOption<String?>(it.id, it.name.orEmpty()) },
            selected = customerId, onDismiss = { customerPick = false },
        ) { customerId = it }
    }
    if (confirmDelete) ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { confirmDelete = false }, onConfirm = {
        actions.run { app.api.deleteQuote(ws.id, quoteId); app.realtime.invalidate(Topic.QUOTES); nav.back() }
    })
}

@Composable
private fun TotalRow(label: String, value: String, bold: Boolean = false) {
    Row {
        Text(label, modifier = Modifier.weight(1f), color = if (bold) K.colors.ink else K.colors.inkMuted, fontWeight = if (bold) FontWeight.SemiBold else FontWeight.Normal)
        Text(value, fontWeight = if (bold) FontWeight.Bold else FontWeight.Normal, style = if (bold) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyMedium)
    }
}

@Composable
fun CustomersScreen() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val actions = rememberActions()
    val list = rememberQuery(ws.id, topics = setOf(Topic.QUOTES)) { app.api.listCustomers(ws.id) }
    var editing by remember { mutableStateOf<CustomerResponse?>(null) }
    var creating by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf<CustomerResponse?>(null) }
    Scaffold(
        topBar = { KTopBar(stringResource(R.string.nav_customers), onBack = { nav.back() }) },
        floatingActionButton = { KFab(stringResource(R.string.customers_new)) { creating = true } },
        containerColor = K.colors.surface,
    ) { pad ->
        QueryContent(list, Modifier.padding(pad)) { customers ->
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp)) {
                if (customers.isEmpty()) item { EmptyState(stringResource(R.string.customers_empty)) }
                items(customers, key = { it.id.orEmpty() }) { c ->
                    ListRow(
                        c.name.orEmpty(),
                        subtitle = listOfNotNull(c.contactName, c.phone, c.email).joinToString(" · "),
                        trailing = { IconButton(onClick = { deleting = c }) { Icon(Solar.Trash, stringResource(R.string.common_delete), tint = K.colors.inkFaint) } },
                        onClick = { editing = c },
                    )
                    KDivider()
                }
            }
        }
    }
    if (creating || editing != null) {
        val c = editing
        FormDialog(
            stringResource(if (c == null) R.string.customers_new else R.string.common_edit),
            listOf(
                FormField("name", stringResource(R.string.common_name), c?.name.orEmpty(), required = true),
                FormField("contact", stringResource(R.string.customer_contact), c?.contactName.orEmpty()),
                FormField("phone", stringResource(R.string.common_phone), c?.phone.orEmpty(), keyboard = KeyboardType.Phone),
                FormField("email", stringResource(R.string.common_email), c?.email.orEmpty(), keyboard = KeyboardType.Email),
                FormField("tax", stringResource(R.string.customer_tax_code), c?.taxCode.orEmpty()),
                FormField("address", stringResource(R.string.common_address), c?.address.orEmpty(), multiline = true),
                FormField("note", stringResource(R.string.common_note), c?.note.orEmpty(), multiline = true),
            ),
            onDismiss = { creating = false; editing = null },
        ) { v ->
            val body = CustomerRequest(
                address = v["address"], contactName = v["contact"], email = v["email"], name = v["name"], note = v["note"], phone = v["phone"], taxCode = v["tax"],
            )
            actions.run {
                if (c == null) app.api.createCustomer(ws.id, body) else app.api.updateCustomer(ws.id, c.id.orEmpty(), body)
                list.refresh()
            }
        }
    }
    deleting?.let { c ->
        ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { deleting = null }, onConfirm = {
            actions.run { app.api.deleteCustomer(ws.id, c.id.orEmpty()); list.refresh() }
        })
    }
}

