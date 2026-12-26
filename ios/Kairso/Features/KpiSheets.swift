import SwiftUI

private let kpiRoles = ["performer", "controller", "approver"]

extension KPISheetResponse: Identifiable { var id: String { memberId ?? "" } }

private extension KPISheetResponse {
    func signature(_ role: String) -> KPISignature? { signatures?.first { $0.role == role } }

    /// Who signed as [role], or who should.
    func signer(_ role: String) -> String? {
        if let s = signature(role) { return s.name }
        switch role {
        case "performer": return memberName
        case "controller": return controller?.name
        default: return approver?.name
        }
    }
}

private struct SheetStatus: View {
    let sheet: KPISheetResponse
    var body: some View {
        let (key, hue): (String, Hue) = {
            if sheet.canSign == true { return ("kpi_sheet_waiting_you", K.violet) }
            if sheet.status == "completed" { return ("kpi_sheet_completed", K.green) }
            if sheet.status == "in_progress" {
                if sheet.nextRole == "controller" { return ("kpi_sheet_waiting_controller", K.orange) }
                if sheet.nextRole == "approver" { return ("kpi_sheet_waiting_approver", K.orange) }
                return ("kpi_sheet_in_progress", K.orange)
            }
            return ("kpi_sheet_unsigned", K.blue)
        }()
        Pill(text: L(key), hue: hue)
    }
}

/// The month's sheets the user may see: their own, those they sign, or everyone's for managers.
struct KpiSheetsTab: View {
    let month: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @EnvironmentObject private var router: Router
    @StateObject private var sheets = Query<[KPISheetResponse]>()

    var body: some View {
        QueryView(query: sheets) { all in
            List {
                if all.isEmpty { Text(L("analytics_no_data")).foregroundStyle(K.inkFaint) }
                ForEach(all.filter { $0.canSign == true } + all.filter { $0.canSign != true }) { s in
                    Button { router.go(.kpiSheet(s.id, month)) } label: {
                        HStack(spacing: 10) {
                            AvatarView(name: s.memberName, url: s.memberAvatar, size: 32, profileId: s.memberId)
                            VStack(alignment: .leading, spacing: 4) {
                                Text(s.memberName ?? "").foregroundStyle(K.ink)
                                SheetStatus(sheet: s)
                            }
                            Spacer()
                            Text(fmtNumber(s.totalKpi) + "%").font(.title3.bold()).foregroundStyle(K.accentInk)
                        }
                    }
                }
            }
        }
        .query(sheets, id: month, topics: [.performance]) { try await app.api.listKpiSheets(workspaceId: ws.id, month: month) }
    }
}

/// One member's KPI sheet: criteria, signatures and PDF export.
struct KpiSheetView: View {
    let memberId: String
    let monthKeyValue: String
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var sheet = Query<KPISheetResponse>()
    @State private var signing: String?
    @State private var removing: String?
    @State private var busy = false
    @State private var share: SharedFile?

    var body: some View {
        QueryView(query: sheet) { s in
            List {
                Section {
                    HStack {
                        Text(L("kpi_total")).font(.headline)
                        Spacer()
                        Text(fmtNumber(s.totalKpi) + "%").font(.title2.bold()).foregroundStyle(K.accentInk)
                    }
                    SheetStatus(sheet: s)
                    if s.frozen == true, abs((s.totalKpi ?? 0) - (s.liveTotalKpi ?? 0)) >= 0.05 {
                        Text(L("kpi_sheet_live_differs", fmtNumber(s.totalKpi), fmtNumber(s.liveTotalKpi))).font(.caption).foregroundStyle(K.inkFaint)
                    }
                } header: { Text(monthTitle) }
                ForEach(s.groups ?? [], id: \.code) { g in
                    Section(g.label ?? "") {
                        ForEach(g.rows ?? [], id: \.no) { r in
                            HStack {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(r.label ?? "")
                                    Text(([L("kpi_sheet_weight", fmtNumber(r.weight))] + (r.notes ?? [])).joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                                }
                                Spacer()
                                Mono(fmtNumber(r.result) + "%", color: K.ink)
                            }
                        }
                    }
                }
                Section(L("kpi_sheet_signatures")) {
                    ForEach(kpiRoles, id: \.self) { role in signatureRow(s, role) }
                }
                if s.canSign == true, let role = s.nextRole, kpiRoles.contains(role) {
                    Button { signing = role } label: {
                        Text(L("kpi_sheet_sign_as", L("kpi_role_\(role)").lowercased())).font(.headline).frame(maxWidth: .infinity)
                    }
                    .disabled(busy)
                }
            }
        }
        .background(K.bg)
        .navigationTitle(L("kpi_sheet_of", sheet.data?.memberName ?? ""))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Button {
                    Task { await app.run {
                        let data = try await app.api.exportKpiPdf(workspaceId: ws.id, month: monthKeyValue, memberId: memberId)
                        share = SharedFile(url: try app.exportFile(data, name: "\(L("file_kpi"))-\(sheet.data?.memberAlias ?? memberId)-\(monthKeyValue).pdf"))
                    } }
                } label: { Image(systemName: "square.and.arrow.down") }
                    .accessibilityLabel(L("common_export_pdf"))
                    .disabled(sheet.data == nil)
            }
        }
        .query(sheet, id: "\(memberId)-\(monthKeyValue)", topics: [.performance]) { try await app.api.getKpiSheet(workspaceId: ws.id, memberId: memberId, month: monthKeyValue) }
        .sheet(item: $share) { ShareSheet(items: [$0.url]) }
        .alert(L("kpi_sheet_title"), isPresented: Binding(get: { signing != nil }, set: { if !$0 { signing = nil } }), presenting: signing) { role in
            Button(L("common_cancel"), role: .cancel) {}
            Button(L("kpi_sheet_sign")) { submit { try await app.api.signKpiSheet(workspaceId: ws.id, memberId: memberId, role: role, month: monthKeyValue) } }
        } message: { _ in Text(L(sheet.data?.frozen == true ? "kpi_sheet_confirm_sign" : "kpi_sheet_confirm_freeze")) }
        .alert(L("sign_remove"), isPresented: Binding(get: { removing != nil }, set: { if !$0 { removing = nil } }), presenting: removing) { role in
            Button(L("common_cancel"), role: .cancel) {}
            Button(L("sign_remove"), role: .destructive) { submit { try await app.api.unsignKpiSheet(workspaceId: ws.id, memberId: memberId, role: role, month: monthKeyValue) } }
        } message: { _ in Text(L("kpi_sheet_confirm_unsign")) }
    }

    private var monthTitle: String { "\(monthKeyValue.suffix(2))/\(monthKeyValue.prefix(4))" }

    private func signatureRow(_ s: KPISheetResponse, _ role: String) -> some View {
        let sig = s.signature(role)
        let who = s.signer(role)
        let state = sig != nil ? L("kpi_sheet_signed_on", fmtDate(sig?.signedAt)) : L(who == nil ? "kpi_sheet_configure_hint" : "kpi_sheet_unsigned")
        return HStack(spacing: 10) {
            Image(systemName: sig != nil ? "checkmark.circle.fill" : "circle").foregroundStyle(sig != nil ? K.green.vivid : K.inkFaint)
            VStack(alignment: .leading, spacing: 2) {
                Text(who ?? L("kpi_sheet_not_configured"))
                Text(L("kpi_role_\(role)") + " · " + state).font(.caption).foregroundStyle(K.inkFaint)
            }
            Spacer()
            if s.canUnsign == role { Button(L("sign_remove")) { removing = role }.font(.subheadline).buttonStyle(.borderless).disabled(busy) }
        }
    }

    /// Reloads after a refusal too: someone else may have signed first.
    private func submit(_ call: @escaping () async throws -> KPISheetResponse) {
        Task {
            busy = true
            await app.run { _ = try await call() }
            await sheet.reload()
            busy = false
        }
    }
}
