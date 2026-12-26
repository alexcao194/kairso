import SwiftUI

/// What saving an account does to its QR picture.
enum QRChoice: Equatable {
    case keep, remove, new(Data)
}

/// The QR picture in the account form. A new one is uploaded when the form is saved.
struct BankQRSection: View {
    let saved: String?
    @Binding var choice: QRChoice

    private var hasPicture: Bool {
        switch choice {
        case .keep: return saved?.isEmpty == false
        case .remove: return false
        case .new: return true
        }
    }

    var body: some View {
        Section {
            if case .new(let data) = choice, let image = UIImage(data: data) {
                picture(Image(uiImage: image))
            } else if choice == .keep, let saved, let url = URL(string: saved), hasPicture {
                AsyncImage(url: url) { picture($0) } placeholder: { ProgressView().frame(maxWidth: .infinity, minHeight: 160) }
            }
            KPhotoPicker(L(hasPicture ? "bank_qr_change" : "bank_qr_add")) { choice = .new($0) }
            if hasPicture { Button(L("bank_qr_remove"), role: .destructive) { choice = .remove } }
        } header: { Text(L("bank_qr")) } footer: { Text(L("bank_qr_hint")) }
    }

    private func picture(_ image: Image) -> some View {
        image.resizable().scaledToFit().frame(maxWidth: .infinity, maxHeight: 160).accessibilityLabel(L("bank_qr"))
    }
}

/// Opens the account's QR picture; nothing when it has none.
struct BankQRButton: View {
    let a: BankAccountResponse
    let action: () -> Void

    var body: some View {
        if a.qrUrl?.isEmpty == false {
            Button(action: action) { Image(systemName: "qrcode").font(.title3).frame(minWidth: 44, minHeight: 44) }
                .buttonStyle(.borderless)
                .accessibilityLabel(L("bank_qr"))
        }
    }
}

/// The QR picture, large enough to scan, and saved or shared from here: a banking app on this same
/// phone can only read it from the photos.
struct BankQRSheet: View {
    let a: BankAccountResponse
    @State private var image: UIImage?
    @State private var error: Error?
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        KNavStack {
            ScrollView {
                VStack(spacing: 16) {
                    if let image {
                        // On white, so that dark mode doesn't stop a camera from reading it.
                        Image(uiImage: image).resizable().scaledToFit().background(Color.white)
                            .clipShape(RoundedRectangle(cornerRadius: 12)).frame(maxWidth: 420).accessibilityLabel(L("bank_qr"))
                        Button { presentShareSheet([image]) } label: { Label(L("bank_qr_share"), systemImage: "square.and.arrow.up") }
                            .buttonStyle(.borderedProminent)
                    } else if let error {
                        Text(error.localizedDescription).foregroundStyle(K.inkFaint)
                    } else {
                        ProgressView().frame(minHeight: 260)
                    }
                    BankAccountLabel(a: a)
                }
                .frame(maxWidth: .infinity)
                .padding()
            }
            .navigationTitle(L("bank_qr"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button(L("common_close")) { dismiss() } } }
        }
        .task {
            guard let url = a.qrUrl.flatMap(URL.init(string:)) else { return }
            do {
                let data = try await URLSession.shared.data(from: url).0
                guard let picture = UIImage(data: data) else { throw URLError(.cannotDecodeContentData) }
                image = picture
            } catch is CancellationError {
            } catch { self.error = error }
        }
    }
}
