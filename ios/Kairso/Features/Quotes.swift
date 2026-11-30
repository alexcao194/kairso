import SwiftUI

private let quoteStatuses = ["draft", "sent", "accepted", "rejected", "expired", "cancelled"]

struct QuotesView: View {
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @Environment(Router.self) private var router
    @State private var status: String?
    @State private var list = Paged<QuoteSummaryResponse>()
    @State private var creating = false

    var body: some View {
        List {
            ChipRow(options: [String?.none] + quoteStatuses.map { Optional($0) }, selected: $status) { $0 == nil ? L("common_all") : quoteStatusLabel($0) }
                .listRowInsets(EdgeInsets()).listRowBackground(Color.clear)
            if list.items.isEmpty, !list.loading { EmptyStateView(text: L("quotes_empty"), systemImage: "doc.plaintext") }
            ForEach(list.items, id: \.id) { q in
                Button { router.go(.quote(q.id ?? "")) } label: {
                    VStack(alignment: .leading, spacing: 4) {
                        HStack(spacing: 6) {
                            Mono(q.number ?? "")
                            if (q.version ?? 1) > 1 { Mono("v\(q.version ?? 1)") }
                            Spacer()
                            Pill(text: quoteStatusLabel(q.status), hue: K.quote(q.status), dot: true)
                        }
                        Text(q.title ?? q.moduleName ?? "").foregroundStyle(K.ink).lineLimit(2)
                        HStack {
                            Text([q.customerName, q.projectName, fmtDate(q.issueDate)].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                            Spacer()
                            Text(formatMoney(q.grandTotal, currency: q.currency, minorUnits: q.minorUnits)).font(.subheadline.weight(.semibold))
                        }
                    }
                }
                .buttonStyle(.plain)
            }
            if list.hasMore { Button(L("common_load_more")) { Task { await list.loadMore() } } }
        }
        .listStyle(.plain)
        .navigationTitle(L("quotes_title"))
        .toolbar { ToolbarItem(placement: .primaryAction) { Button { creating = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("quotes_new")) } }
        .refreshable { await list.reload() }
        .paged(list, id: "\(ws.id)-\(status ?? "")", topics: [.quotes]) { page in
            let r = try await app.api.listQuotes(workspaceId: ws.id, status: status, limit: 30, page: page)
            return (r.items ?? [], r.hasMore ?? false)
        }
        .sheet(isPresented: $creating) { NewQuoteSheet { router.go(.quote($0)) } }
    }
}

/// Pick project → module → customer, then create a draft from the module's tasks.
private struct NewQuoteSheet: View {
    let onCreated: (String) -> Void
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @Environment(\.dismiss) private var dismiss
    @State private var projects = Query<[ProjectResponse]>()
    @State private var modules = Query<[ModuleResponse]>()
    @State private var customers = Query<[CustomerResponse]>()
    @State private var projectId = ""
    @State private var moduleId = ""
    @State private var customerId = ""

    var body: some View {
        NavigationStack {
            Form {
                Text(L("quotes_new_hint")).font(.footnote).foregroundStyle(K.inkFaint)
                Picker(L("meeting_project"), selection: $projectId) {
                    Text("—").tag("")
                    ForEach(projects.data ?? [], id: \.id) { Text($0.name ?? "").tag($0.id ?? "") }
                }
                Picker(L("quote_module"), selection: $moduleId) {
                    Text("—").tag("")
                    ForEach(modules.data ?? [], id: \.id) { Text($0.name ?? "").tag($0.id ?? "") }
                }
                Picker(L("quote_customer"), selection: $customerId) {
                    Text(L("common_none")).tag("")
                    ForEach(customers.data ?? [], id: \.id) { Text($0.name ?? "").tag($0.id ?? "") }
                }
            }
            .navigationTitle(L("quotes_new")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_create")) {
                        Task {
                            await app.run {
                                let q = try await app.api.createQuote(workspaceId: ws.id, body: CreateQuoteRequest(customerId: customerId.isEmpty ? nil : customerId, moduleId: moduleId))
                                app.realtime.invalidate(.quotes)
                                dismiss()
                                onCreated(q.id ?? "")
                            }
                        }
                    }
                    .disabled(moduleId.isEmpty)
                }
            }
            .query(projects, id: ws.id) { try await app.api.allProjects(ws.id) }
            .query(modules, id: projectId) { projectId.isEmpty ? [] : try await app.api.allModules(projectId) }
            .query(customers, id: ws.id) { try await app.api.listCustomers(workspaceId: ws.id) }
        }
    }
}

private extension QuoteItemResponse {
    var request: QuoteItemRequest { QuoteItemRequest(description: description, discountPercent: discountPercent, name: name, quantity: quantity, unit: unit, unitPrice: unitPrice) }
}

struct QuoteDetailView: View {
    let quoteId: String
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @Environment(Router.self) private var router
    @State private var quote = Query<QuoteResponse>()
    @State private var editingItem: SheetID?
    @State private var editingInfo = false
    @State private var share: SharedFile?
    @State private var confirmDelete = false

    var body: some View {
        QueryView(query: quote) { q in content(q) }
            .navigationTitle(quote.data?.number ?? L("quotes_title"))
            .navigationBarTitleDisplayMode(.inline)
            .query(quote, id: quoteId, topics: [.quotes]) { try await app.api.getQuote(workspaceId: ws.id, quoteId: quoteId) }
    }

    @ViewBuilder
    private func content(_ q: QuoteResponse) -> some View {
        let editable = q.editable == true
        List {
            Section {
                HStack {
                    VStack(alignment: .leading) {
                        Text(q.title ?? q.moduleName ?? "").font(.headline)
                        Text([q.projectName, q.moduleName].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                    }
                    Spacer()
                    Pill(text: quoteStatusLabel(q.status), hue: K.quote(q.status), dot: true)
                }
                LabeledContent(L("quote_customer"), value: q.customer?.name ?? "—")
                LabeledContent(L("quote_issue_date"), value: fmtDate(q.issueDate))
                LabeledContent(L("quote_valid_until"), value: fmtDate(q.validUntil))
                LabeledContent(L("quote_currency"), value: q.currency ?? "")
                if editable { Button { editingInfo = true } label: { Label(L("common_edit"), systemImage: "pencil") } }
            }
            Section {
                ForEach(Array((q.items ?? []).enumerated()), id: \.offset) { i, it in
                    Button { if editable { editingItem = SheetID("\(i)") } } label: {
                        VStack(alignment: .leading, spacing: 2) {
                            HStack { Text(it.name ?? "").foregroundStyle(K.ink); Spacer(); Text(formatMoney(it.lineTotal, currency: q.currency, minorUnits: q.minorUnits)).fontWeight(.semibold) }
                            Mono("\(fmtNumber(it.quantity, 2)) \(it.unit ?? "") × \(formatMoney(it.unitPrice, currency: q.currency, minorUnits: q.minorUnits))" + ((it.discountPercent ?? 0) > 0 ? " · −\(fmtNumber(it.discountPercent))%" : ""))
                            if let d = it.description, !d.isEmpty { Text(d).font(.caption).foregroundStyle(K.inkMuted) }
                        }
                    }
                    .buttonStyle(.plain)
                }
                if editable { Button { editingItem = SheetID("new") } label: { Label(L("quote_add_item"), systemImage: "plus") } }
            } header: { Text(L("quote_items")) }
            Section {
                LabeledContent(L("quote_subtotal"), value: formatMoney(q.subtotal, currency: q.currency, minorUnits: q.minorUnits))
                if (q.discountTotal ?? 0) > 0 { LabeledContent(L("quote_discount"), value: "−" + formatMoney(q.discountTotal, currency: q.currency, minorUnits: q.minorUnits)) }
                LabeledContent("\(L("quote_tax")) \(fmtNumber(q.vatRate))%", value: formatMoney(q.taxTotal, currency: q.currency, minorUnits: q.minorUnits))
                LabeledContent { Text(formatMoney(q.grandTotal, currency: q.currency, minorUnits: q.minorUnits)).font(.headline) } label: { Text(L("quote_grand_total")).font(.headline) }
                if let w = q.amountInWords, !w.isEmpty { Text(w).font(.caption).foregroundStyle(K.inkMuted) }
            }
            if !(q.notes ?? "").isEmpty || !(q.terms ?? "").isEmpty {
                Section {
                    if let n = q.notes, !n.isEmpty { VStack(alignment: .leading) { Text(L("quote_notes")).font(.caption).foregroundStyle(K.inkFaint); Text(n) } }
                    if let t = q.terms, !t.isEmpty { VStack(alignment: .leading) { Text(L("quote_terms")).font(.caption).foregroundStyle(K.inkFaint); Text(t) } }
                }
            }
            if !(q.signatures ?? []).isEmpty {
                Section(L("meeting_signatures")) {
                    ForEach(q.signatures ?? [], id: \.role) { s in
                        LabeledContent(L("quote_signed_by", s.name ?? ""), value: signatureText(s))
                    }
                }
            }
            if (q.versions ?? []).count > 1 {
                Section(L("quote_versions")) {
                    ForEach(q.versions ?? [], id: \.id) { v in
                        Button { if v.id != quoteId { router.go(.quote(v.id ?? "")) } } label: {
                            HStack { Text("\(v.number ?? "") · v\(v.version ?? 1)"); Spacer(); Pill(text: quoteStatusLabel(v.status), hue: K.quote(v.status)) }
                        }
                    }
                }
            }
            if !(q.events ?? []).isEmpty {
                Section(L("quote_activity")) {
                    ForEach(Array((q.events ?? []).enumerated()), id: \.offset) { _, e in
                        VStack(alignment: .leading) {
                            Text(e.type ?? "")
                            Text([e.actorName, e.note, relativeTime(e.createdAt)].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                        }
                    }
                }
            }
        }
        .refreshable { await quote.reload() }
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Menu {
                    if q.status == "draft" { Button(L("quote_send")) { act { try await app.api.sendQuote(workspaceId: ws.id, quoteId: quoteId) } } }
                    if q.status == "sent" {
                        Button(L("quote_accept")) { act { try await app.api.setQuoteStatus(workspaceId: ws.id, quoteId: quoteId, body: SetQuoteStatusRequest(status: "accepted")) } }
                        Button(L("quote_reject")) { act { try await app.api.setQuoteStatus(workspaceId: ws.id, quoteId: quoteId, body: SetQuoteStatusRequest(status: "rejected")) } }
                    }
                    if (q.signatures ?? []).contains(where: { $0.role == "preparer" }) {
                        Button(L("sign_remove")) { act { try await app.api.unsignQuote(workspaceId: ws.id, quoteId: quoteId, role: "preparer") } }
                    } else {
                        Button(L("sign_preparer")) { act { try await app.api.signQuote(workspaceId: ws.id, quoteId: quoteId, role: "preparer") } }
                    }
                    Button(L("common_export_pdf")) { export(pdf: true, q) }
                    Button(L("common_export_excel")) { export(pdf: false, q) }
                    Button(L("quote_duplicate")) { Task { await app.run { let n = try await app.api.duplicateQuote(workspaceId: ws.id, quoteId: quoteId); router.go(.quote(n.id ?? "")) } } }
                    if q.status != "draft" { Button(L("quote_new_version")) { Task { await app.run { let n = try await app.api.createQuoteVersion(workspaceId: ws.id, quoteId: quoteId); router.go(.quote(n.id ?? "")) } } } }
                    if q.status == "draft" { Button(L("common_delete"), role: .destructive) { confirmDelete = true } }
                } label: { Image(systemName: "ellipsis.circle") }
            }
        }
        .sheet(item: $share) { ShareSheet(items: [$0.url]) }
        .sheet(item: $editingItem) { s in itemSheet(q, index: Int(s.id)) }
        .sheet(isPresented: $editingInfo) { QuoteInfoSheet(quote: q) { body in save(q, items: nil, body) } }
        .confirmationDialog(L("common_confirm_delete"), isPresented: $confirmDelete, titleVisibility: .visible) {
            Button(L("common_delete"), role: .destructive) { Task { await app.run { try await app.api.deleteQuote(workspaceId: ws.id, quoteId: quoteId); app.realtime.invalidate(.quotes); router.back() } } }
        }
    }

    private func itemSheet(_ q: QuoteResponse, index: Int?) -> some View {
        let existing = index.flatMap { (q.items ?? []).indices.contains($0) ? q.items![$0] : nil }
        let units = q.minorUnits
        return FormSheet(title: L(existing == nil ? "quote_add_item" : "common_edit"), fields: [
            FieldSpec(id: "name", label: L("quote_item_name"), initial: existing?.name ?? "", required: true),
            FieldSpec(id: "desc", label: L("common_description"), initial: existing?.description ?? "", multiline: true),
            FieldSpec(id: "qty", label: L("quote_qty"), initial: existing.map { fmtNumber($0.quantity, 3) } ?? "1", keyboard: .decimalPad),
            FieldSpec(id: "unit", label: L("quote_unit"), initial: existing?.unit ?? ""),
            FieldSpec(id: "price", label: L("quote_unit_price"), initial: existing.map { fmtNumber(fromMinor($0.unitPrice, units), units ?? 0) } ?? "", keyboard: .decimalPad),
            FieldSpec(id: "disc", label: L("quote_discount_pct"), initial: existing.map { fmtNumber($0.discountPercent) } ?? "0", keyboard: .decimalPad),
        ], extra: {
            if let index, existing != nil {
                Button(L("common_delete"), role: .destructive) {
                    var list = (q.items ?? []).map(\.request)
                    list.remove(at: index)
                    save(q, items: list, nil)
                }
            }
        }) { v in
            let item = QuoteItemRequest(description: (v["desc"] ?? "").isEmpty ? nil : v["desc"], discountPercent: parseDecimal(v["disc"] ?? ""), name: v["name"],
                                        quantity: parseDecimal(v["qty"] ?? "") ?? 1, unit: (v["unit"] ?? "").isEmpty ? nil : v["unit"],
                                        unitPrice: toMinor(parseDecimal(v["price"] ?? "") ?? 0, units))
            var list = (q.items ?? []).map(\.request)
            if let index, list.indices.contains(index) { list[index] = item } else { list.append(item) }
            save(q, items: list, nil)
        }
    }

    private func save(_ q: QuoteResponse, items: [QuoteItemRequest]?, _ override: UpdateQuoteRequest?) {
        var body = override ?? UpdateQuoteRequest(
            currency: q.currency, customerId: q.customerId, discountAmount: q.discountAmount, discountPercent: q.discountPercent, discountType: q.discountType,
            issueDate: q.issueDate, items: nil, language: q.language, notes: q.notes, terms: q.terms, title: q.title, validUntil: q.validUntil, vatRate: q.vatRate)
        body.items = items ?? (q.items ?? []).map(\.request)
        act { try await app.api.updateQuote(workspaceId: ws.id, quoteId: quoteId, body: body) }
    }

    private func act(_ block: @escaping () async throws -> QuoteResponse) {
        Task { await app.run { quote.data = try await block() } }
    }

    private func export(pdf: Bool, _ q: QuoteResponse) {
        Task { await app.run {
            let data = pdf ? try await app.api.exportQuotePdf(workspaceId: ws.id, quoteId: quoteId) : try await app.api.exportQuote(workspaceId: ws.id, quoteId: quoteId)
            share = SharedFile(url: try app.exportFile(data, name: "\(q.number ?? "quote").\(pdf ? "pdf" : "xlsx")"))
        } }
    }
}

private struct QuoteInfoSheet: View {
    let quote: QuoteResponse
    let onSave: (UpdateQuoteRequest) -> Void
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @Environment(\.dismiss) private var dismiss
    @State private var customers = Query<[CustomerResponse]>()
    @State private var title = ""
    @State private var customerId = ""
    @State private var issue = Date()
    @State private var valid = Date()
    @State private var vat = ""
    @State private var disc = ""
    @State private var notes = ""
    @State private var terms = ""

    var body: some View {
        NavigationStack {
            Form {
                TextField(L("common_title"), text: $title)
                Picker(L("quote_customer"), selection: $customerId) {
                    Text(L("common_none")).tag("")
                    ForEach(customers.data ?? [], id: \.id) { Text($0.name ?? "").tag($0.id ?? "") }
                }
                DatePicker(L("quote_issue_date"), selection: $issue, displayedComponents: .date)
                DatePicker(L("quote_valid_until"), selection: $valid, displayedComponents: .date)
                TextField(L("quote_vat_rate"), text: $vat).keyboardType(.decimalPad)
                TextField(L("quote_discount_pct"), text: $disc).keyboardType(.decimalPad)
                TextField(L("quote_notes"), text: $notes, axis: .vertical)
                TextField(L("quote_terms"), text: $terms, axis: .vertical)
            }
            .navigationTitle(L("common_edit")).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("common_save")) {
                        let d = parseDecimal(disc)
                        onSave(UpdateQuoteRequest(
                            currency: quote.currency, customerId: customerId.isEmpty ? nil : customerId, discountAmount: quote.discountAmount, discountPercent: d,
                            discountType: (d ?? 0) > 0 ? "percent" : quote.discountType, issueDate: dayKey(issue), items: nil, language: quote.language,
                            notes: notes, terms: terms, title: title.isEmpty ? nil : title, validUntil: dayKey(valid), vatRate: parseDecimal(vat)))
                        dismiss()
                    }
                }
            }
            .query(customers, id: ws.id) { try await app.api.listCustomers(workspaceId: ws.id) }
            .onAppear {
                title = quote.title ?? ""; customerId = quote.customerId ?? ""
                issue = parseDate(quote.issueDate) ?? Date(); valid = parseDate(quote.validUntil) ?? Date()
                vat = fmtNumber(quote.vatRate); disc = fmtNumber(quote.discountPercent); notes = quote.notes ?? ""; terms = quote.terms ?? ""
            }
        }
    }
}

extension CustomerResponse: Identifiable {}

struct CustomersView: View {
    @Environment(AppModel.self) private var app
    @Environment(WorkspaceContext.self) private var ws
    @State private var list = Query<[CustomerResponse]>()
    @State private var editing: CustomerResponse?
    @State private var creating = false

    var body: some View {
        List {
            if let items = list.data {
                if items.isEmpty { EmptyStateView(text: L("customers_empty")) }
                ForEach(items) { c in
                    Button { editing = c } label: {
                        VStack(alignment: .leading) {
                            Text(c.name ?? "").foregroundStyle(K.ink)
                            Text([c.contactName, c.phone, c.email].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                        }
                    }
                    .swipeActions {
                        Button(L("common_delete"), role: .destructive) { Task { await app.run { try await app.api.deleteCustomer(workspaceId: ws.id, customerId: c.id ?? ""); await list.reload() } } }
                    }
                }
            } else { LoadingView() }
        }
        .navigationTitle(L("nav_customers"))
        .toolbar { ToolbarItem(placement: .primaryAction) { Button { creating = true } label: { Image(systemName: "plus") }.accessibilityLabel(L("customers_new")) } }
        .refreshable { await list.reload() }
        .query(list, id: ws.id, topics: [.quotes]) { try await app.api.listCustomers(workspaceId: ws.id) }
        .sheet(isPresented: $creating) { form(nil) }
        .sheet(item: $editing) { form($0) }
    }

    private func form(_ c: CustomerResponse?) -> some View {
        FormSheet(title: L(c == nil ? "customers_new" : "common_edit"), fields: [
            FieldSpec(id: "name", label: L("common_name"), initial: c?.name ?? "", required: true),
            FieldSpec(id: "contact", label: L("customer_contact"), initial: c?.contactName ?? ""),
            FieldSpec(id: "phone", label: L("common_phone"), initial: c?.phone ?? "", keyboard: .phonePad),
            FieldSpec(id: "email", label: L("common_email"), initial: c?.email ?? "", keyboard: .emailAddress),
            FieldSpec(id: "tax", label: L("customer_tax_code"), initial: c?.taxCode ?? ""),
            FieldSpec(id: "address", label: L("common_address"), initial: c?.address ?? "", multiline: true),
            FieldSpec(id: "note", label: L("common_note"), initial: c?.note ?? "", multiline: true),
        ]) { v in
            let body = CustomerRequest(address: v["address"], contactName: v["contact"], email: v["email"], name: v["name"], note: v["note"], phone: v["phone"], taxCode: v["tax"])
            Task { await app.run {
                if let c { _ = try await app.api.updateCustomer(workspaceId: ws.id, customerId: c.id ?? "", body: body) } else { _ = try await app.api.createCustomer(workspaceId: ws.id, body: body) }
                await list.reload()
            } }
        }
    }
}
