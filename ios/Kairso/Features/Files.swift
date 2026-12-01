import SwiftUI

private func findNode(_ nodes: [TreeNode], _ id: String) -> TreeNode? {
    for n in nodes {
        if n.id == id { return n }
        if let f = findNode(n.children ?? [], id) { return f }
    }
    return nil
}

extension FileResponse: Identifiable {}
extension TreeNode: Identifiable {}

struct FilesView: View {
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @StateObject private var tree = Query<TreeResponse>()
    @State private var path: [String] = []
    @State private var newFolder = false
    @State private var importing = false
    @State private var busy = false
    @State private var fileMenu: FileResponse?
    @State private var folderMenu: TreeNode?

    var body: some View {
        List {
            if let t = tree.data {
                let node = path.last.flatMap { findNode(t.folders ?? [], $0) }
                let folders = node?.children ?? (path.isEmpty ? t.folders ?? [] : [])
                let files = node?.files ?? (path.isEmpty ? t.rootFiles ?? [] : [])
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
                if busy { Text(L("common_uploading")).foregroundStyle(K.inkFaint) }
                if folders.isEmpty && files.isEmpty { EmptyStateView(text: L("files_empty"), systemImage: "folder") }
                ForEach(folders) { f in
                    Button { path.append(f.id ?? "") } label: {
                        HStack(spacing: 12) {
                            Image(systemName: f.locked == true ? "folder.badge.gearshape" : "folder.fill").foregroundStyle(K.amber.vivid)
                            VStack(alignment: .leading) {
                                Text(f.name ?? "").foregroundStyle(K.ink)
                                Text([f.locked == true ? L("files_locked") : nil, "\((f.children?.count ?? 0) + (f.files?.count ?? 0))"].compactMap { $0 }.joined(separator: " · "))
                                    .font(.caption).foregroundStyle(K.inkFaint)
                            }
                            Spacer()
                            if f.isPublic == true { Pill(text: L("files_public"), hue: K.green) }
                        }
                    }
                    .contextMenu { folderActions(f) }
                    .swipeActions { Button(L("common_more")) { folderMenu = f } }
                }
                ForEach(files) { f in
                    Button { if let u = URL(string: f.url ?? "") { UIApplication.shared.open(u) } } label: {
                        HStack(spacing: 12) {
                            Image(systemName: "doc").foregroundStyle(K.accent)
                            VStack(alignment: .leading) {
                                Text(f.name ?? "").foregroundStyle(K.ink)
                                Text("\(formatBytes(f.sizeBytes)) · \(fmtDate(f.updatedAt ?? f.createdAt))").font(.caption).foregroundStyle(K.inkFaint)
                            }
                            Spacer()
                            if f.isPublic == true { Image(systemName: "globe").foregroundStyle(K.green.vivid) }
                        }
                    }
                    .swipeActions { Button(L("common_more")) { fileMenu = f } }
                    .contextMenu { Button(L("common_more")) { fileMenu = f } }
                }
            } else if let e = tree.error {
                ErrorStateView(error: e) { Task { await tree.reload() } }
            } else { LoadingView() }
        }
        .navigationTitle(L("files_title"))
        .toolbar {
            ToolbarItemGroup(placement: .primaryAction) {
                Button { newFolder = true } label: { Image(systemName: "folder.badge.plus") }.accessibilityLabel(L("files_new_folder"))
                Button { importing = true } label: { Image(systemName: "square.and.arrow.up") }.accessibilityLabel(L("files_upload"))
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
                run { _ = try await app.api.createFolder(workspaceId: ws.id, body: CreateFolderRequest(name: v["v"], parentId: path.last)) }
            }
        }
        .sheet(item: $fileMenu) { f in FileSheet(file: f, presign: presignAndUpload) { Task { await tree.reload() } } }
        .confirmationDialog(folderMenu?.name ?? "", isPresented: Binding(get: { folderMenu != nil }, set: { if !$0 { folderMenu = nil } }), titleVisibility: .visible) {
            if let f = folderMenu { folderActions(f) }
        }
    }

    @ViewBuilder
    private func folderActions(_ f: TreeNode) -> some View {
        Button(L(f.isPublic == true ? "files_make_private" : "files_make_public")) {
            run { _ = try await app.api.updateFolder(workspaceId: ws.id, folderId: f.id ?? "", body: UpdateFolderRequest(isPublic: f.isPublic != true)) }
        }
        if f.locked != true {
            Button(L("common_delete"), role: .destructive) { run { try await app.api.deleteFolder(workspaceId: ws.id, folderId: f.id ?? "") } }
        }
    }

    /// Presign through the file manager (validated against workspace settings), then upload.
    private func presignAndUpload(_ f: PickedFile) async throws -> (String, Int) {
        let p = try await app.api.presignFileUpload(workspaceId: ws.id, body: PresignUploadRequest(contentType: f.contentType, filename: f.name, sizeBytes: f.data.count))
        guard let up = p.uploadUrl, let obj = p.objectName else { throw APIError(status: 0, message: "No upload URL") }
        try await app.client.uploadToPresigned(up, method: p.method, data: f.data, contentType: f.contentType, fileName: f.name)
        return (obj, f.data.count)
    }

    private func run(_ block: @escaping () async throws -> Void) {
        Task { await app.run { try await block(); await tree.reload() } }
    }
}

private struct FileSheet: View {
    let file: FileResponse
    let presign: (PickedFile) async throws -> (String, Int)
    let onChanged: () -> Void
    @EnvironmentObject private var app: AppModel
    @EnvironmentObject private var ws: WorkspaceContext
    @Environment(\.dismiss) private var dismiss
    @StateObject private var versions = Query<[FileVersionResponse]>()
    @State private var renaming = false
    @State private var importing = false
    @State private var confirmDelete = false

    var body: some View {
        KNavStack {
            List {
                if let u = URL(string: file.url ?? "") { Link(destination: u) { Label(L("common_open"), systemImage: "arrow.up.forward.square") } }
                Button { renaming = true } label: { Label(L("common_rename"), systemImage: "pencil") }
                Button { act { _ = try await app.api.updateFile(workspaceId: ws.id, fileId: file.id ?? "", body: UpdateFileRequest(isPublic: file.isPublic != true)) } } label: {
                    Label(L(file.isPublic == true ? "files_make_private" : "files_make_public"), systemImage: file.isPublic == true ? "lock" : "globe")
                }
                Button { importing = true } label: { Label(L("files_new_version"), systemImage: "square.and.arrow.up") }
                if let v = versions.data, !v.isEmpty {
                    Section(L("files_versions")) {
                        ForEach(v, id: \.id) { ver in
                            HStack {
                                VStack(alignment: .leading) { Text(fmtDateTime(ver.createdAt)); Text(formatBytes(ver.sizeBytes)).font(.caption).foregroundStyle(K.inkFaint) }
                                Spacer()
                                Button(L("files_restore")) { act { _ = try await app.api.restoreFileVersion(workspaceId: ws.id, fileId: file.id ?? "", versionId: ver.id ?? "") } }.buttonStyle(.bordered)
                            }
                        }
                    }
                }
                Button(L("common_delete"), role: .destructive) { confirmDelete = true }
            }
            .navigationTitle(file.name ?? "").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button(L("common_done")) { dismiss() } } }
            .query(versions, id: file.id ?? "") { (try? await app.api.listFileVersions(workspaceId: ws.id, fileId: file.id ?? "")) ?? [] }
            .sheet(isPresented: $renaming) {
                FormSheet(title: L("common_rename"), fields: [FieldSpec(id: "v", label: L("common_name"), initial: file.name ?? "", required: true)]) { v in
                    act { _ = try await app.api.updateFile(workspaceId: ws.id, fileId: file.id ?? "", body: UpdateFileRequest(name: v["v"])) }
                }
            }
            .fileImporter(isPresented: $importing, allowedContentTypes: [.item]) { r in
                guard case .success(let url) = r, let f = try? PickedFile.read(url) else { return }
                act {
                    let (obj, size) = try await presign(f)
                    _ = try await app.api.addFileVersion(workspaceId: ws.id, fileId: file.id ?? "", body: CreateVersionRequest(contentType: f.contentType, objectName: obj, sizeBytes: size))
                }
            }
            .confirmationDialog(L("common_confirm_delete"), isPresented: $confirmDelete, titleVisibility: .visible) {
                Button(L("common_delete"), role: .destructive) { act { try await app.api.deleteFile(workspaceId: ws.id, fileId: file.id ?? "") } }
            }
        }
    }

    private func act(_ block: @escaping () async throws -> Void) {
        Task {
            let ok = await app.run { try await block(); onChanged() }
            if ok { dismiss() }
        }
    }
}
