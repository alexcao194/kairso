import SwiftUI

extension BankAccountResponse: Identifiable {}

private func vnd(_ n: Int?) -> String { formatMoney(n, currency: "VND", minorUnits: 0) }

/// `top`, then the user's own pay of a month and the bank accounts it goes to, when the workspace uses payroll.
struct MyPayList<Top: View>: View {
    @ViewBuilder let top: () -> Top
    @EnvironmentObject private var ws: WorkspaceContext

    var body: some View {
        if ws.payrollOn { PayList(top: top) } else { List { top() } }
    }
}

private struct PayList<Top: View>: View {
    let top: () -> Top
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var pay = Query<MyPayResponse>()
    @StateObject private var accounts = Query<[BankAccountResponse]>()
    @State private var month = startOfMonth(Date())
    @State private var editing: BankAccountResponse?
    @State private var creating = false
    @State private var primary = false
    @State private var qr = QRChoice.keep
    @State private var showingQR: BankAccountResponse?
    @State private var deleting: BankAccountResponse?
    /// Amounts are hidden each time the screen opens, and again when the app leaves the foreground.
    @State private var amountsShown = false
    @Environment(\.scenePhase) private var scenePhase

    var body: some View {
        List {
            top()
            Section(L("payroll_title")) { MonthSwitcher(month: $month).listRowInsets(EdgeInsets()) }
            Section {
                QueryView(query: pay) { payRows($0) }
            } footer: {
                if let row = pay.data?.pay, row.salary != nil { Text(notes(row)) }
            }
            Section {
                ForEach(accounts.data ?? []) { a in
                    HStack {
                        Button { primary = a.isPrimary == true; qr = .keep; editing = a } label: {
                            BankAccountLabel(a: a).frame(maxWidth: .infinity, alignment: .leading).contentShape(Rectangle())
                        }
                        BankQRButton(a: a) { showingQR = a }
                    }
                    .buttonStyle(.borderless)
                    .swipeActions { Button(L("common_delete")) { deleting = a }.tint(.red) }
                }
                Button { primary = accounts.data?.isEmpty != false; qr = .keep; creating = true } label: { Label(L("bank_add"), systemImage: "plus") }
            } header: { Text(L("bank_accounts")) } footer: { Text(L(accounts.data?.isEmpty == true ? "bank_empty" : "bank_hint")) }
        }
        .onValueChange(of: scenePhase) { phase in if phase != .active { amountsShown = false } }
        .refreshable { await pay.reload(); await accounts.reload() }
        .query(pay, id: ws.id + monthKey(month), topics: [.payroll]) { try await app.api.myPayOfAMonth(workspaceId: ws.id, month: monthKey(month)) }
        .query(accounts, id: ws.id, topics: [.payroll]) { try await app.api.myBankAccounts(workspaceId: ws.id) }
        .sheet(isPresented: $creating) { form(nil) }
        .sheet(item: $editing) { form($0) }
        .sheet(item: $showingQR) { BankQRSheet(a: $0) }
        .confirmationDialog(L("common_confirm_delete"), isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } }), titleVisibility: .visible, presenting: deleting) { a in
            Button(L("common_delete"), role: .destructive) {
                Task { await app.run { _ = try await app.api.removeABankAccountOfMine(workspaceId: ws.id, accountId: a.id ?? ""); await accounts.reload() } }
            }
        }
    }

    @ViewBuilder private func payRows(_ p: MyPayResponse) -> some View {
        if let row = p.pay, row.salary != nil {
            VStack(alignment: .leading, spacing: 2) {
                Text(L("payroll_net")).font(.subheadline).foregroundStyle(K.inkFaint)
                HStack {
                    Text(money(row.net)).font(.largeTitle.bold()).minimumScaleFactor(0.6).lineLimit(1)
                    Spacer()
                    Button { amountsShown.toggle() } label: {
                        Image(systemName: amountsShown ? "eye.slash" : "eye").frame(width: 44, height: 44).contentShape(Rectangle())
                    }
                    .buttonStyle(.borderless)
                    .accessibilityLabel(L(amountsShown ? "payroll_hide" : "payroll_show"))
                }
            }
            line(L("payroll_salary"), money(row.salary))
            line(L("payroll_hours"), "\(fmtNumber(row.hours)) / \(fmtNumber(p.settings?.standardHours))h")
            line(L("payroll_hourly_pay"), money(row.hourlyPay))
            line(L("payroll_kpi"), "\(fmtNumber(row.kpi)) / \(fmtNumber(p.settings?.standardKpi))%")
            line(L("payroll_gross"), money(row.gross))
            line(L("payroll_tax", fmtNumber(p.settings?.taxPercent, 2) + "%"), "−" + money((row.gross ?? 0) - (row.net ?? 0)))
        } else {
            Text(L("payroll_no_salary")).foregroundStyle(K.inkFaint)
            line(L("payroll_hours"), fmtNumber(p.pay?.hours) + "h")
        }
    }

    private func money(_ n: Int?) -> String { amountsShown ? vnd(n) : "••••••" }

    private func line(_ label: String, _ value: String) -> some View {
        HStack { Text(label).foregroundStyle(K.inkMuted); Spacer(); Text(value) }
    }

    private func notes(_ row: PayrollRowResponse) -> String {
        [row.kpiAdjusted == true ? L("payroll_kpi_adjusted", fmtNumber(row.realKpi) + "%") : nil, row.kpiClosed == true ? nil : L("payroll_provisional")]
            .compactMap { $0 }.joined(separator: "\n")
    }

    private func form(_ a: BankAccountResponse?) -> some View {
        // The only account, or the current primary, stays primary until another one takes over.
        let locked = a?.isPrimary == true || accounts.data?.isEmpty != false
        return FormSheet(title: L(a == nil ? "bank_add" : "common_edit"), fields: [
            FieldSpec(id: "bank", label: L("bank_name"), initial: a?.bankName ?? "", required: true),
            FieldSpec(id: "number", label: L("bank_number"), initial: a?.accountNumber ?? "", keyboard: .asciiCapable, required: true),
            FieldSpec(id: "holder", label: L("bank_holder"), initial: a?.accountHolder ?? "", required: true),
            FieldSpec(id: "branch", label: L("bank_branch"), initial: a?.branch ?? ""),
        ], extra: {
            BankQRSection(saved: a?.qrUrl, choice: $qr)
            if !locked { Section { Toggle(L("bank_make_primary"), isOn: $primary) } }
        }) { v in
            let (primary, qr) = (primary, qr)
            Task { await app.run {
                var url: String?
                switch qr {
                case .keep: break
                case .remove: url = ""
                case .new(let data): url = try await app.upload(PickedFile(name: "qr.jpg", contentType: "image/jpeg", data: data), kind: "bank_qr").fileURL
                }
                let body = SaveBankAccountRequest(accountHolder: v["holder"], accountNumber: v["number"], bankName: v["bank"], branch: v["branch"], isPrimary: primary, qrUrl: url)
                if let id = a?.id { _ = try await app.api.changeABankAccountOfMine(workspaceId: ws.id, accountId: id, body: body) }
                else { _ = try await app.api.addABankAccountOfMine(workspaceId: ws.id, body: body) }
                await accounts.reload()
            } }
        }
    }
}
