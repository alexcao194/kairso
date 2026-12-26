package com.kairso.app.data

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import com.kairso.app.AppContainer
import com.kairso.app.data.api.ApiException
import com.kairso.app.data.api.generated.CreatePresignedUploadURLRequest
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** A file picked on the device, read into memory for upload. */
class PickedFile(val name: String, val contentType: String, val bytes: ByteArray)

data class UploadedFile(val fileUrl: String, val fileName: String, val contentType: String, val sizeBytes: Long)

suspend fun readPicked(context: Context, uri: Uri): PickedFile = withContext(Dispatchers.IO) {
    val cr = context.contentResolver
    var name = "file"
    cr.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
        if (c.moveToFirst()) name = c.getString(0) ?: name
    }
    val type = cr.getType(uri) ?: "application/octet-stream"
    val bytes = cr.openInputStream(uri)?.use { it.readBytes() } ?: throw ApiException(0, "Cannot read file")
    PickedFile(name, type, bytes)
}

/**
 * Upload through `POST /v1/uploads/presigned/url` (kinds: user, bank_qr, project_file,
 * workspace_file, task_file, task_comment_file, module_file), like web/lib/upload.ts.
 */
suspend fun AppContainer.upload(file: PickedFile, kind: String, owner: String? = null): UploadedFile {
    val p = api.createPresignedUploadUrl(CreatePresignedUploadURLRequest(contentType = file.contentType, filename = file.name, kind = kind, owner = owner))
    val uploadUrl = p.uploadUrl ?: throw ApiException(0, "No upload URL")
    client.uploadToPresigned(uploadUrl, p.method, file.bytes, file.contentType, file.name)
    return UploadedFile(p.fileUrl ?: throw ApiException(0, "No file URL"), file.name, file.contentType, file.bytes.size.toLong())
}
