import Foundation
import UniformTypeIdentifiers

/// A file picked on the device, read into memory for upload.
struct PickedFile: Sendable {
    let name: String
    let contentType: String
    let data: Data

    init(name: String, contentType: String? = nil, data: Data) {
        self.name = name
        self.data = data
        self.contentType = contentType
            ?? UTType(filenameExtension: (name as NSString).pathExtension)?.preferredMIMEType
            ?? "application/octet-stream"
    }

    static func read(_ url: URL) throws -> PickedFile {
        let scoped = url.startAccessingSecurityScopedResource()
        defer { if scoped { url.stopAccessingSecurityScopedResource() } }
        return PickedFile(name: url.lastPathComponent, data: try Data(contentsOf: url))
    }
}

struct UploadedFile: Sendable {
    let fileURL: String
    let fileName: String
    let contentType: String
    let size: Int
}

extension AppModel {
    /// Upload through `POST /v1/uploads/presigned/url` (kinds: user, bank_qr, project_file,
    /// workspace_file, task_file, task_comment_file, module_file), like web/lib/upload.ts.
    func upload(_ f: PickedFile, kind: String, owner: String? = nil) async throws -> UploadedFile {
        let p = try await api.createPresignedUploadUrl(body: CreatePresignedUploadURLRequest(contentType: f.contentType, filename: f.name, kind: kind, owner: owner))
        guard let up = p.uploadUrl, let url = p.fileUrl else { throw APIError(status: 0, message: "No upload URL") }
        try await client.uploadToPresigned(up, method: p.method, data: f.data, contentType: f.contentType, fileName: f.name)
        return UploadedFile(fileURL: url, fileName: f.name, contentType: f.contentType, size: f.data.count)
    }

    /// Write [data] to a temporary file to share (PDF / Excel exports).
    func exportFile(_ data: Data, name: String) throws -> URL {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("exports", isDirectory: true)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let url = dir.appendingPathComponent(name.replacingOccurrences(of: "/", with: "_"))
        try data.write(to: url)
        return url
    }
}
