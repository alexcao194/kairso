import PhotosUI
import SwiftUI
import UIKit

// iOS 15 stand-ins for SwiftUI APIs that need iOS 16/17. Each one uses the
// native API when it is available and a close equivalent otherwise.

// MARK: Navigation

/// `NavigationStack { }` on iOS 16+, a stack-style `NavigationView` before.
struct KNavStack<Content: View>: View {
    private let content: () -> Content
    init(@ViewBuilder _ content: @escaping () -> Content) { self.content = content }

    var body: some View {
        if #available(iOS 16, *) {
            NavigationStack(root: content)
        } else {
            NavigationView(content: content).navigationViewStyle(.stack)
        }
    }
}

/// A navigation stack driven by an array of routes (`NavigationStack(path:)` on iOS 16+).
/// Before iOS 16 every pushed route is a hidden `NavigationLink` activated by the path.
struct KPathStack<Root: View>: View {
    @Binding var path: [Route]
    let root: Root
    let destination: (Route) -> AnyView

    init(path: Binding<[Route]>, @ViewBuilder root: () -> Root, destination: @escaping (Route) -> AnyView) {
        _path = path
        self.root = root()
        self.destination = destination
    }

    var body: some View {
        if #available(iOS 16, *) {
            NavigationStack(path: $path) { root.navigationDestination(for: Route.self, destination: destination) }
        } else {
            NavigationView { LegacyLevel(path: $path, level: 0, destination: destination, content: AnyView(root)) }
                .navigationViewStyle(.stack)
        }
    }
}

private struct LegacyLevel: View {
    @Binding var path: [Route]
    let level: Int
    let destination: (Route) -> AnyView
    let content: AnyView

    var body: some View {
        content.background(
            NavigationLink(
                isActive: Binding(
                    get: { path.count > level },
                    set: { active in if !active, path.count > level { path.removeSubrange(level...) } }
                )
            ) {
                if path.count > level {
                    LegacyLevel(path: $path, level: level + 1, destination: destination, content: destination(path[level]))
                }
            } label: { EmptyView() }
            .hidden()
        )
    }
}

/// `NavigationLink(value:)` on iOS 16+; before that, a row that pushes the route on the current tab.
struct RouteLink<Label: View>: View {
    @EnvironmentObject private var router: Router
    let route: Route
    let label: Label

    init(_ route: Route, @ViewBuilder label: () -> Label) {
        self.route = route
        self.label = label()
    }

    var body: some View {
        if #available(iOS 16, *) {
            NavigationLink(value: route) { label }
        } else {
            Button { router.go(route) } label: {
                HStack {
                    label
                    Spacer(minLength: 4)
                    Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundColor(Color(.tertiaryLabel))
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
        }
    }
}

// MARK: Modifiers

enum KDetent { case medium, large }

extension View {
    /// `onChange(of:)` with only the new value (iOS 17 two-value form when available).
    @ViewBuilder
    func onValueChange<V: Equatable>(of value: V, _ action: @escaping (V) -> Void) -> some View {
        if #available(iOS 17, *) {
            onChange(of: value) { _, new in action(new) }
        } else {
            onChange(of: value, perform: action)
        }
    }

    /// Sheet heights; ignored before iOS 16 (sheets are full height there).
    @ViewBuilder
    func kDetents(_ detents: KDetent...) -> some View {
        if #available(iOS 16, *) {
            presentationDetents(Set(detents.map { $0 == .medium ? PresentationDetent.medium : .large }))
        } else {
            self
        }
    }

    @ViewBuilder
    func kScrollDismissesKeyboard() -> some View {
        if #available(iOS 16, *) { scrollDismissesKeyboard(.interactively) } else { self }
    }
}

// MARK: Controls

/// A text field that grows vertically (`TextField(axis: .vertical)` on iOS 16+, `TextEditor` before).
struct KMultiField: View {
    let title: String
    @Binding var text: String
    var lines: ClosedRange<Int>?

    init(_ title: String, text: Binding<String>, lines: ClosedRange<Int>? = nil) {
        self.title = title
        _text = text
        self.lines = lines
    }

    var body: some View {
        if #available(iOS 16, *) {
            if let lines {
                TextField(title, text: $text, axis: .vertical).lineLimit(lines)
            } else {
                TextField(title, text: $text, axis: .vertical)
            }
        } else {
            ZStack(alignment: .topLeading) {
                if text.isEmpty {
                    Text(title).foregroundColor(Color(.placeholderText)).padding(.top, 8).padding(.leading, 5)
                }
                TextEditor(text: $text)
                    .frame(minHeight: CGFloat(max(lines?.lowerBound ?? 2, 1)) * 22)
                    .padding(.horizontal, -4)
            }
        }
    }
}

/// `LabeledContent` on iOS 16+; a label / trailing value row before.
struct KLabeled<Label: View, Content: View>: View {
    private let label: Label
    private let content: Content
    private let isValue: Bool

    init(@ViewBuilder content: () -> Content, @ViewBuilder label: () -> Label) {
        self.label = label()
        self.content = content()
        isValue = false
    }

    fileprivate init(label: Label, content: Content, isValue: Bool) {
        self.label = label
        self.content = content
        self.isValue = isValue
    }

    var body: some View {
        if #available(iOS 16, *) {
            LabeledContent { content } label: { label }
        } else {
            HStack {
                label
                Spacer(minLength: 8)
                if isValue {
                    content.foregroundColor(.secondary).multilineTextAlignment(.trailing)
                } else {
                    content
                }
            }
        }
    }
}

extension KLabeled where Label == Text, Content == Text {
    init(_ title: String, value: String) { self.init(label: Text(title), content: Text(value), isValue: true) }
}

extension KLabeled where Label == Text {
    init(_ title: String, @ViewBuilder content: () -> Content) { self.init(label: Text(title), content: content(), isValue: false) }
}

/// `ShareLink` on iOS 16+; a button opening the share sheet before.
struct KShareLink<Label: View>: View {
    let item: String
    let label: Label

    init(item: String, @ViewBuilder label: () -> Label) {
        self.item = item
        self.label = label()
    }

    var body: some View {
        if #available(iOS 16, *) {
            ShareLink(item: item) { label }
        } else {
            Button { presentShareSheet([item]) } label: { label }
        }
    }
}

@MainActor
func presentShareSheet(_ items: [Any]) {
    guard let scene = UIApplication.shared.connectedScenes.compactMap({ $0 as? UIWindowScene }).first(where: { $0.activationState == .foregroundActive }),
          var top = scene.windows.first(where: \.isKeyWindow)?.rootViewController else { return }
    while let next = top.presentedViewController { top = next }
    let vc = UIActivityViewController(activityItems: items, applicationActivities: nil)
    vc.popoverPresentationController?.sourceView = top.view
    top.present(vc, animated: true)
}

/// Picks one image from the photo library and hands back its data (JPEG/PNG bytes).
struct KPhotoPicker: View {
    let title: String
    let onPick: (Data) -> Void
    @State private var showing = false

    init(_ title: String, onPick: @escaping (Data) -> Void) {
        self.title = title
        self.onPick = onPick
    }

    var body: some View {
        Button(title) { showing = true }
            .sheet(isPresented: $showing) {
                PHPickerSheet { data in
                    showing = false
                    if let data { onPick(data) }
                }
                .ignoresSafeArea()
            }
    }
}

private struct PHPickerSheet: UIViewControllerRepresentable {
    let done: (Data?) -> Void

    func makeUIViewController(context: Context) -> PHPickerViewController {
        var config = PHPickerConfiguration()
        config.filter = .images
        config.selectionLimit = 1
        let vc = PHPickerViewController(configuration: config)
        vc.delegate = context.coordinator
        return vc
    }

    func updateUIViewController(_ vc: PHPickerViewController, context: Context) {}
    func makeCoordinator() -> Coordinator { Coordinator(done: done) }

    final class Coordinator: NSObject, PHPickerViewControllerDelegate {
        let done: (Data?) -> Void
        init(done: @escaping (Data?) -> Void) { self.done = done }

        func picker(_ picker: PHPickerViewController, didFinishPicking results: [PHPickerResult]) {
            guard let provider = results.first?.itemProvider, provider.canLoadObject(ofClass: UIImage.self) else {
                done(nil)
                return
            }
            provider.loadObject(ofClass: UIImage.self) { [done] object, _ in
                let data = (object as? UIImage)?.jpegData(compressionQuality: 0.9)
                DispatchQueue.main.async { done(data) }
            }
        }
    }
}
