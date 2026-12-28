import SwiftUI

private func findNode(_ nodes: [TreeNode], _ id: String) -> TreeNode? {
    for n in nodes {
        if n.id == id { return n }
        if let f = findNode(n.children ?? [], id) { return f }
    }
    return nil
}

/// Every file under `nodes`, with the name of the folder it sits in.
private func allFiles(_ nodes: [TreeNode], _ root: [FileResponse]) -> [(file: FileResponse, folder: String?)] {
    func walk(_ n: TreeNode) -> [(file: FileResponse, folder: String?)] {
        (n.files ?? []).map { ($0, n.name) } + (n.children ?? []).flatMap(walk)
    }
    return root.map { ($0, nil) } + nodes.flatMap(walk)
}

private let extKind: [String: String] = [
    "jpg": "image", "jpeg": "image", "png": "image", "gif": "image", "webp": "image", "svg": "image", "heic": "image",
    "mp4": "video", "mov": "video", "webm": "video", "mkv": "video",
    "pdf": "pdf",
    "doc": "doc", "docx": "doc", "odt": "doc", "rtf": "doc", "txt": "doc", "md": "doc",
    "xls": "sheet", "xlsx": "sheet", "ods": "sheet", "csv": "sheet",
    "ppt": "slide", "pptx": "slide", "odp": "slide", "key": "slide",
    "zip": "archive", "rar": "archive", "7z": "archive", "tar": "archive", "gz": "archive",
]
private let fileKinds = ["all", "image", "pdf", "doc", "sheet", "slide", "video", "archive", "other"]

/// Same classification as web/lib/domain/files.ts.
private func fileKind(_ f: FileResponse) -> String {
    let ct = (f.contentType ?? "").lowercased()
    if ct.hasPrefix("image/") { return "image" }
    if ct.hasPrefix("video/") { return "video" }
    if ct.contains("pdf") { return "pdf" }
    return extKind[((f.name ?? "") as NSString).pathExtension.lowercased()] ?? "other"
}

private func kindIcon(_ kind: String) -> String {
    switch kind {
    case "image": return "photo"
    case "video": return "film"
    case "archive": return "doc.zipper"
    case "pdf", "doc", "sheet", "slide": return "doc.text"
    default: return "doc"
    }
}

extension FileResponse: Identifiable {}
extension TreeNode: Identifiable {}
extension TrashItemResponse: Identifiable {}

struct FilesView: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var tree = Query<TreeResponse>()
    @State private var path: [String] = []
    @State private var search = ""
    @State private var kind = "all"
    @State private var newFolder = false
    @State private var importing = false
    @State private var showTrash = false
    @State private var busy = false
    @State private var fileMenu: FileResponse?
    @State private var folderMenu: TreeNode?

    private var canManage: Bool { ws.can("files.manage") }

    var body: some View {
        List {
            if let t = tree.data {
                // Searching or filtering by type looks through every folder, like the web file manager.
                let q = search.trimmingCharacters(in: .whitespaces)
                if !q.isEmpty || kind != "all" {
                    let found = allFiles(t.folders ?? [], t.rootFiles ?? []).filter {
                        (q.isEmpty || ($0.file.name ?? "").localizedStandardContains(q)) && (kind == "all" || fileKind($0.file) == kind)
                    }
                    if found.isEmpty { EmptyStateView(text: L("files_no_results"), systemImage: "magnifyingglass") }
                    ForEach(found, id: \.file.id) { fileRow($0.file, folder: $0.folder) }
                } else {
                    let node = path.last.flatMap { findNode(t.folders ?? [], $0) }
                    let folders = node?.children ?? (path.isEmpty ? t.folders ?? [] : [])
                    let files = node?.files ?? (path.isEmpty ? t.rootFiles ?? [] : [])
                    crumbs(t)
                    if busy { Text(L("common_uploading")).foregroundStyle(K.inkFaint) }
                    if folders.isEmpty && files.isEmpty { EmptyStateView(text: L("files_empty"), systemImage: "folder") }
                    ForEach(folders) { folderRow($0) }
                    ForEach(files) { fileRow($0, folder: nil) }
                }
            } else if let e = tree.error {
                ErrorStateView(error: e) { Task { await tree.reload() } }
            } else { LoadingView() }
        }
        .navigationTitle(L("files_title"))
        .searchable(text: $search, placement: .navigationBarDrawer(displayMode: .always), prompt: L("files_search"))
        .toolbar {
            ToolbarItemGroup(placement: .primaryAction) {
                Menu {
                    Picker(L("files_kind_all"), selection: $kind) {
                        ForEach(fileKinds, id: \.self) { Text(L("files_kind_\($0)")).tag($0) }
                    }
                } label: { Image(systemName: kind == "all" ? "line.3.horizontal.decrease.circle" : "line.3.horizontal.decrease.circle.fill") }
                    .accessibilityLabel(L("files_kind_all"))
                if canManage {
                    Menu {
                        Button { importing = true } label: { Label(L("files_upload"), systemImage: "square.and.arrow.up") }
                        Button { newFolder = true } label: { Label(L("files_new_folder"), systemImage: "folder.badge.plus") }
                        Button { showTrash = true } label: { Label(L("files_trash"), systemImage: "trash") }
                    } label: { Image(systemName: "plus.circle") }
                        .accessibilityLabel(L("common_more"))
                }
            }
        }
        .refreshable { await tree.reload() }
        .query(tree, id: ws.id, topics: [.files, .projects, .modules]) { try await app.api.getFileTree(workspaceId: ws.id) }
        .fileImporter(isPresented: $importing, allowedContentTypes: [.item]) { r in
            guard case .success(let url) = r, let f = try? PickedFile.read(url) else { return }
            busy = true
            Task {
                await app.run {
                    let (obj, size) = try await presignAndUpload(f)
                    _ = try await app.api.createFile(workspaceId: ws.id, body: CreateFileRequest(contentType: f.contentType, folderId: path.last, name: f.name, objectName: obj, sizeBytes: size))
                    await tree.reload()
                }
                busy = false
            }
        }
        .sheet(isPresented: $newFolder) {
            FormSheet(title: L("files_new_folder"), fields: [FieldSpec(id: "v", label: L("common_name"), required: true)], confirm: L("common_create")) { v in
                Task {
                    await app.run {
                        _ = try await app.api.createFolder(workspaceId: ws.id, body: CreateFolderRequest(name: v["v"], parentId: path.last))
                        await tree.reload()
                    }
                }
            }
        }
        .sheet(item: $fileMenu) { f in
            FileSheet(file: f, canManage: canManage, folders: tree.data?.folders ?? [], presign: presignAndUpload) { Task { await tree.reload() } }
        }
        .sheet(item: $folderMenu) { f in
            // Folders are listed only while browsing, so the open one is the parent.
            FolderSheet(folder: f, parentId: path.last, canManage: canManage, folders: tree.data?.folders ?? []) { Task { await tree.reload() } }
        }
        .sheet(isPresented: $showTrash) { TrashView { Task { await tree.reload() } } }
    }

    private func crumbs(_ t: TreeResponse) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 4) {
                Button(L("files_root")) { path = [] }
                ForEach(Array(path.enumerated()), id: \.offset) { i, id in
                    Text("/").foregroundStyle(K.inkFaint)
                    Button(findNode(t.folders ?? [], id)?.name ?? "") { path = Array(path.prefix(i + 1)) }
                }
            }
            .buttonStyle(.borderless)
        }
    }

    private func more(_ action: @escaping () -> Void) -> some View {
        Button(action: action) { Image(systemName: "ellipsis").foregroundStyle(K.inkFaint).frame(width: 36, height: 36) }
            .buttonStyle(.borderless).accessibilityLabel(L("common_more"))
    }

    private func folderRow(_ f: TreeNode) -> some View {
        Button { path.append(f.id ?? "") } label: {
            HStack(spacing: 12) {
                Image(systemName: f.locked == true ? "folder.badge.gearshape" : "folder.fill").foregroundStyle(K.amber.vivid).frame(width: 26)
                VStack(alignment: .leading) {
                    Text(f.name ?? "").foregroundStyle(K.ink)
                    Text([f.locked == true ? L("files_locked") : nil, "\((f.children?.count ?? 0) + (f.files?.count ?? 0))"].compactMap { $0 }.joined(separator: " · "))
                        .font(.caption).foregroundStyle(K.inkFaint)
                }
                Spacer()
                if f.isPublic == true { Pill(text: L("files_public"), hue: K.green) }
                more { folderMenu = f }
            }
        }
    }

    private func fileRow(_ f: FileResponse, folder: String?) -> some View {
        Button { if let u = URL(string: f.url ?? "") { UIApplication.shared.open(u) } } label: {
            HStack(spacing: 12) {
                Image(systemName: kindIcon(fileKind(f))).foregroundStyle(K.accent).frame(width: 26)
                VStack(alignment: .leading) {
                    Text(f.name ?? "").foregroundStyle(K.ink)
                    Text([folder, formatBytes(f.sizeBytes), fmtDate(f.updatedAt ?? f.createdAt)].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                }
                Spacer()
                if f.isPublic == true { Image(systemName: "globe").foregroundStyle(K.green.vivid) }
                more { fileMenu = f }
            }
        }
    }

    /// Presign through the file manager (validated against workspace settings), then upload.
    private func presignAndUpload(_ f: PickedFile) async throws -> (String, Int) {
        let p = try await app.api.presignFileUpload(workspaceId: ws.id, body: PresignUploadRequest(contentType: f.contentType, filename: f.name, sizeBytes: f.data.count))
        guard let up = p.uploadUrl, let obj = p.objectName else { throw APIError(status: 0, message: "No upload URL") }
        try await app.client.uploadToPresigned(up, method: p.method, data: f.data, contentType: f.contentType, fileName: f.name)
        return (obj, f.data.count)
    }
}

/// Copies a link and closes the sheet it was in.
private struct CopyLinkButton: View {
    let label: String
    let icon: String
    let link: String
    let done: String
    @EnvironmentObject private var app: AppModel
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        Button {
            UIPasteboard.general.string = link
            app.toast = done
            dismiss()
        } label: { Label(label, systemImage: icon) }
    }
}

/// Picks the folder to move into; "" is the top level.
private struct MoveSheet: View {
    let folders: [TreeNode]
    let current: String?
    /// The folder being moved: it cannot go into itself or anything below it.
    var moving: String?
    let onPick: (String) -> Void
    @State private var search = ""
    @Environment(\.dismiss) private var dismiss

    private struct Target: Identifiable { let id: String, name: String, depth: Int, path: String }

    private var targets: [Target] {
        func walk(_ nodes: [TreeNode], _ path: [String]) -> [Target] {
            nodes.flatMap { n -> [Target] in
                guard let id = n.id, id != moving else { return [] }
                return [Target(id: id, name: n.name ?? "", depth: path.count + 1, path: path.joined(separator: " / "))] + walk(n.children ?? [], path + [n.name ?? ""])
            }
        }
        return [Target(id: "", name: L("files_root"), depth: 0, path: "")] + walk(folders, [])
    }

    var body: some View {
        let q = search.trimmingCharacters(in: .whitespaces)
        let shown = targets.filter { q.isEmpty || $0.name.localizedStandardContains(q) }
        KNavStack {
            List {
                if shown.isEmpty { EmptyStateView(text: L("files_move_none"), systemImage: "folder") }
                ForEach(shown) { t in
                    Button { dismiss(); onPick(t.id) } label: {
                        HStack(spacing: 10) {
                            Image(systemName: t.id.isEmpty ? "tray.full" : "folder.fill").foregroundStyle(t.id.isEmpty ? K.inkFaint : K.amber.vivid)
                            VStack(alignment: .leading) {
                                Text(t.name).foregroundStyle(K.ink)
                                if !q.isEmpty && !t.path.isEmpty { Text(t.path).font(.caption).foregroundStyle(K.inkFaint) }
                            }
                            Spacer()
                            if t.id == current ?? "" { Image(systemName: "checkmark").foregroundStyle(K.accent) }
                        }
                        .padding(.leading, q.isEmpty ? CGFloat(t.depth) * 16 : 0)
                    }
                    .disabled(t.id == current ?? "")
                }
            }
            .searchable(text: $search, placement: .navigationBarDrawer(displayMode: .always))
            .navigationTitle(L("files_move")).navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button(L("common_cancel")) { dismiss() } } }
        }
    }
}

private struct FileSheet: View {
    let file: FileResponse
    let canManage: Bool
    let folders: [TreeNode]
    let presign: (PickedFile) async throws -> (String, Int)
    let onChanged: () -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @Environment(\.dismiss) private var dismiss
    @StateObject private var versions = Query<[FileVersionResponse]>()
    @State private var renaming = false
    @State private var moving = false
    @State private var importing = false
    @State private var sharing = false
    @State private var busy = false
    @State private var confirmDelete = false

    private var id: String { file.id ?? "" }

    var body: some View {
        KNavStack {
            List {
                Section {
                    if let u = URL(string: file.url ?? "") { Link(destination: u) { Label(L("common_open"), systemImage: "arrow.up.forward.square") } }
                    CopyLinkButton(label: L("files_copy_link"), icon: "link", link: "\(app.serverURL)/files?ws=\(ws.id)&file=\(id)", done: L("files_link_copied"))
                    if canManage {
                        CopyLinkButton(label: L("files_copy_direct_link"), icon: "globe", link: file.url ?? "", done: L("files_direct_link_copied"))
                    }
                    Button { share() } label: {
                        HStack {
                            Label(L("files_share"), systemImage: "square.and.arrow.up")
                            if sharing { Spacer(); ProgressView() }
                        }
                    }
                    .disabled(sharing)
                } footer: {
                    if let by = file.createdByName, !by.isEmpty { Text("\(L("files_uploader")): \(by)") }
                }
                if canManage {
                    Section {
                        Button { renaming = true } label: { Label(L("common_rename"), systemImage: "pencil") }
                        Button { moving = true } label: { Label(L("files_move"), systemImage: "folder") }
                        Button { act(L("files_duplicated")) { _ = try await app.api.copyFile(workspaceId: ws.id, fileId: id) } } label: { Label(L("files_duplicate"), systemImage: "plus.square.on.square") }
                        Button { act { _ = try await app.api.updateFile(workspaceId: ws.id, fileId: id, body: UpdateFileRequest(isPublic: file.isPublic != true)) } } label: {
                            Label(L(file.isPublic == true ? "files_make_private" : "files_make_public"), systemImage: file.isPublic == true ? "lock" : "globe")
                        }
                        Button { importing = true } label: { Label(L("files_new_version"), systemImage: "square.and.arrow.up") }
                    }
                }
                if let v = versions.data, !v.isEmpty {
                    Section(L("files_versions")) {
                        ForEach(v, id: \.id) { ver in
                            HStack {
                                VStack(alignment: .leading) {
                                    Text(fmtDateTime(ver.createdAt))
                                    Text([formatBytes(ver.sizeBytes), ver.createdByName ?? ""].filter { !$0.isEmpty }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                                }
                                Spacer()
                                if ver.isCurrent == true { Pill(text: L("files_current"), hue: K.green) } else if canManage {
                                    Button(L("files_restore")) { act(L("files_restored")) { _ = try await app.api.restoreFileVersion(workspaceId: ws.id, fileId: id, versionId: ver.id ?? "") } }.buttonStyle(.bordered)
                                }
                            }
                        }
                    }
                }
                if canManage { Button(L("common_delete"), role: .destructive) { confirmDelete = true } }
            }
            .disabled(busy)
            .navigationTitle(file.name ?? "").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button(L("common_done")) { dismiss() } } }
            .query(versions, id: id) { (try? await app.api.listFileVersions(workspaceId: ws.id, fileId: id)) ?? [] }
            .sheet(isPresented: $renaming) {
                FormSheet(title: L("common_rename"), fields: [FieldSpec(id: "v", label: L("common_name"), initial: file.name ?? "", required: true)]) { v in
                    act { _ = try await app.api.updateFile(workspaceId: ws.id, fileId: id, body: UpdateFileRequest(name: v["v"])) }
                }
            }
            .sheet(isPresented: $moving) {
                MoveSheet(folders: folders, current: file.folderId) { target in
                    act(L("files_moved")) { _ = try await app.api.updateFile(workspaceId: ws.id, fileId: id, body: UpdateFileRequest(folderId: target)) }
                }
            }
            .fileImporter(isPresented: $importing, allowedContentTypes: [.item]) { r in
                guard case .success(let url) = r, let f = try? PickedFile.read(url) else { return }
                act {
                    let (obj, size) = try await presign(f)
                    _ = try await app.api.addFileVersion(workspaceId: ws.id, fileId: id, body: CreateVersionRequest(contentType: f.contentType, objectName: obj, sizeBytes: size))
                }
            }
            .alert(file.name ?? "", isPresented: $confirmDelete) {
                Button(L("common_delete"), role: .destructive) { act(L("files_moved_to_trash")) { try await app.api.deleteFile(workspaceId: ws.id, fileId: id) } }
                Button(L("common_cancel"), role: .cancel) {}
            } message: { Text(L("files_trash_note")) }
        }
    }

    /// Downloads to a temporary file named like the original, then opens the share sheet.
    private func share() {
        guard let url = URL(string: file.url ?? "") else { return }
        sharing = true
        Task {
            await app.run {
                let (tmp, resp) = try await URLSession.shared.download(from: url)
                if let code = (resp as? HTTPURLResponse)?.statusCode, code >= 400 { throw APIError(status: code, message: "Download failed (\(code))") }
                let dir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
                try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
                let named = dir.appendingPathComponent((file.name ?? "file").replacingOccurrences(of: "/", with: "_"))
                try FileManager.default.moveItem(at: tmp, to: named)
                presentShareSheet([named])
            }
            sharing = false
        }
    }

    private func act(_ success: String? = nil, _ block: @escaping () async throws -> Void) {
        busy = true
        Task {
            let ok = await app.run(success: success) { try await block(); onChanged() }
            busy = false
            if ok { dismiss() }
        }
    }
}

private struct FolderSheet: View {
    let folder: TreeNode
    let parentId: String?
    let canManage: Bool
    let folders: [TreeNode]
    let onChanged: () -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @Environment(\.dismiss) private var dismiss
    @State private var renaming = false
    @State private var moving = false
    @State private var confirmDelete = false

    private var id: String { folder.id ?? "" }

    var body: some View {
        KNavStack {
            List {
                CopyLinkButton(label: L("files_copy_link"), icon: "link", link: "\(app.serverURL)/files?ws=\(ws.id)&folder=\(id)", done: L("files_link_copied"))
                if canManage {
                    Button { act { _ = try await app.api.updateFolder(workspaceId: ws.id, folderId: id, body: UpdateFolderRequest(isPublic: folder.isPublic != true)) } } label: {
                        Label(L(folder.isPublic == true ? "files_make_private" : "files_make_public"), systemImage: folder.isPublic == true ? "lock" : "globe")
                    }
                    if folder.locked != true {
                        Button { renaming = true } label: { Label(L("common_rename"), systemImage: "pencil") }
                        Button { moving = true } label: { Label(L("files_move"), systemImage: "folder") }
                        Button(L("common_delete"), role: .destructive) { confirmDelete = true }
                    }
                }
            }
            .navigationTitle(folder.name ?? "").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button(L("common_done")) { dismiss() } } }
            .sheet(isPresented: $renaming) {
                FormSheet(title: L("common_rename"), fields: [FieldSpec(id: "v", label: L("common_name"), initial: folder.name ?? "", required: true)]) { v in
                    act { _ = try await app.api.updateFolder(workspaceId: ws.id, folderId: id, body: UpdateFolderRequest(name: v["v"])) }
                }
            }
            .sheet(isPresented: $moving) {
                MoveSheet(folders: folders, current: parentId, moving: id) { target in
                    act(L("files_moved")) { _ = try await app.api.updateFolder(workspaceId: ws.id, folderId: id, body: UpdateFolderRequest(parentId: target)) }
                }
            }
            .alert(folder.name ?? "", isPresented: $confirmDelete) {
                Button(L("common_delete"), role: .destructive) { act(L("files_moved_to_trash")) { try await app.api.deleteFolder(workspaceId: ws.id, folderId: id) } }
                Button(L("common_cancel"), role: .cancel) {}
            } message: { Text(L("files_delete_folder_confirm") + " " + L("files_trash_note")) }
        }
    }

    private func act(_ success: String? = nil, _ block: @escaping () async throws -> Void) {
        Task {
            let ok = await app.run(success: success) { try await block(); onChanged() }
            if ok { dismiss() }
        }
    }
}

/// Deleted files and folders: restore them or delete them for good.
private struct TrashView: View {
    let onChanged: () -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @Environment(\.dismiss) private var dismiss
    @StateObject private var trash = Query<[TrashItemResponse]>()
    @State private var purging: [TrashItemResponse] = []
    @State private var confirmPurge = false
    @State private var busy = false

    var body: some View {
        KNavStack {
            List {
                if let items = trash.data {
                    if items.isEmpty { EmptyStateView(text: L("files_trash_empty"), systemImage: "trash") }
                    ForEach(items) { row($0) }
                    if !items.isEmpty { Button(L("files_empty_trash"), role: .destructive) { ask(items) } }
                } else if let e = trash.error {
                    ErrorStateView(error: e) { Task { await trash.reload() } }
                } else { LoadingView() }
            }
            .disabled(busy)
            .navigationTitle(L("files_trash")).navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button(L("common_done")) { dismiss() } } }
            .refreshable { await trash.reload() }
            .query(trash, id: ws.id, topics: [.files]) { try await app.api.listFileTrash(workspaceId: ws.id) }
            .alert(purging.count == 1 ? purging[0].name ?? "" : L("files_empty_trash"), isPresented: $confirmPurge) {
                Button(L("files_delete_forever"), role: .destructive) {
                    let body = request(purging)
                    act { try await app.api.purgeFileTrash(workspaceId: ws.id, body: body) }
                }
                Button(L("common_cancel"), role: .cancel) {}
            } message: { Text(L("files_purge_note")) }
        }
    }

    private func row(_ it: TrashItemResponse) -> some View {
        let isFolder = it.kind == "folder"
        let place = (it.location ?? "").isEmpty ? L("files_root") : it.location ?? ""
        let by = (it.deletedByName ?? "").isEmpty ? "—" : it.deletedByName ?? ""
        return HStack(spacing: 12) {
            Image(systemName: isFolder ? "folder.fill" : "doc").foregroundStyle(isFolder ? K.amber.vivid : K.accent).frame(width: 26)
            VStack(alignment: .leading) {
                Text(it.name ?? "").foregroundStyle(K.ink)
                Text([place, isFolder ? L("files_count", it.fileCount ?? 0) : nil, formatBytes(it.sizeBytes)].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(K.inkFaint)
                Text("\(L("files_deleted_by")): \(by) · \(fmtDate(it.deletedAt))").font(.caption).foregroundStyle(K.inkFaint)
            }
            Spacer()
            Menu {
                Button { act(L("files_restored")) { try await app.api.restoreFileTrash(workspaceId: ws.id, body: request([it])); onChanged() } } label: { Label(L("files_restore"), systemImage: "arrow.uturn.backward") }
                Button(role: .destructive) { ask([it]) } label: { Label(L("files_delete_forever"), systemImage: "trash") }
            } label: { Image(systemName: "ellipsis").foregroundStyle(K.inkFaint).frame(width: 36, height: 36) }
                .accessibilityLabel(L("common_more"))
        }
    }

    private func ask(_ items: [TrashItemResponse]) {
        purging = items
        confirmPurge = true
    }

    private func request(_ items: [TrashItemResponse]) -> TrashRequest {
        TrashRequest(fileIds: items.filter { $0.kind == "file" }.compactMap(\.id), folderIds: items.filter { $0.kind == "folder" }.compactMap(\.id))
    }

    private func act(_ success: String? = nil, _ block: @escaping () async throws -> Void) {
        busy = true
        Task {
            await app.run(success: success) { try await block(); await trash.reload() }
            busy = false
        }
    }
}
