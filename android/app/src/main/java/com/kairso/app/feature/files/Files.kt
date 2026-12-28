package com.kairso.app.feature.files

import com.kairso.app.ui.icons.Solar
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.kairso.app.AppContainer
import com.kairso.app.R
import com.kairso.app.data.PickedFile
import com.kairso.app.data.api.ApiException
import com.kairso.app.data.api.generated.CreateFileRequest
import com.kairso.app.data.api.generated.CreateFolderRequest
import com.kairso.app.data.api.generated.CreateVersionRequest
import com.kairso.app.data.api.generated.FileResponse
import com.kairso.app.data.api.generated.PresignUploadRequest
import com.kairso.app.data.api.generated.TreeNode
import com.kairso.app.ui.components.SearchField
import com.kairso.app.ui.components.ChipRow
import androidx.compose.runtime.saveable.rememberSaveable
import com.kairso.app.data.api.generated.UpdateFileRequest
import com.kairso.app.data.api.generated.UpdateFolderRequest
import com.kairso.app.data.readPicked
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.fmtDate
import com.kairso.app.domain.formatBytes
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.EmptyState
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.KTopBar
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.Pill
import com.kairso.app.ui.components.QueryContent
import com.kairso.app.ui.components.TextFieldDialog
import com.kairso.app.ui.components.openUrl
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.rememberQuery
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.pluralStringResource
import com.kairso.app.data.api.generated.TrashItemResponse
import com.kairso.app.data.api.generated.TrashRequest
import com.kairso.app.ui.components.Actions
import com.kairso.app.ui.components.OptionsSheet
import com.kairso.app.ui.components.SheetOption
import com.kairso.app.ui.components.copyText
import com.kairso.app.ui.components.shareFile
import com.kairso.app.ui.components.shareableFile
import com.kairso.app.ui.shell.LocalNav
import com.kairso.app.ui.theme.K

/** Presign through the file manager (validated against workspace file settings), then upload. */
private suspend fun AppContainer.presignAndUpload(ws: String, f: PickedFile): Pair<String, Long> {
    val p = api.presignFileUpload(ws, PresignUploadRequest(contentType = f.contentType, filename = f.name, sizeBytes = f.bytes.size.toLong()))
    client.uploadToPresigned(p.uploadUrl ?: throw ApiException(0, "No upload URL"), p.method, f.bytes, f.contentType, f.name)
    return (p.objectName ?: throw ApiException(0, "No object name")) to f.bytes.size.toLong()
}

private fun findNode(nodes: List<TreeNode>, id: String): TreeNode? {
    for (n in nodes) {
        if (n.id == id) return n
        findNode(n.children.orEmpty(), id)?.let { return it }
    }
    return null
}

private val EXT_KIND = mapOf(
    "jpg" to "image", "jpeg" to "image", "png" to "image", "gif" to "image", "webp" to "image", "svg" to "image", "heic" to "image",
    "mp4" to "video", "mov" to "video", "webm" to "video", "mkv" to "video",
    "pdf" to "pdf",
    "doc" to "doc", "docx" to "doc", "odt" to "doc", "rtf" to "doc", "txt" to "doc", "md" to "doc",
    "xls" to "sheet", "xlsx" to "sheet", "ods" to "sheet", "csv" to "sheet",
    "ppt" to "slide", "pptx" to "slide", "odp" to "slide", "key" to "slide",
    "zip" to "archive", "rar" to "archive", "7z" to "archive", "tar" to "archive", "gz" to "archive",
)
private val FILE_KINDS = listOf("image", "pdf", "doc", "sheet", "slide", "video", "archive", "other")

/** Same classification as web/lib/domain/files.ts. */
private fun fileKind(f: FileResponse): String {
    val ct = f.contentType.orEmpty().lowercase()
    return when {
        ct.startsWith("image/") -> "image"
        ct.startsWith("video/") -> "video"
        ct.contains("pdf") -> "pdf"
        else -> EXT_KIND[f.name.orEmpty().substringAfterLast('.', "").lowercase()] ?: "other"
    }
}

private fun kindRes(k: String) = when (k) {
    "image" -> R.string.files_kind_image; "pdf" -> R.string.files_kind_pdf; "doc" -> R.string.files_kind_doc
    "sheet" -> R.string.files_kind_sheet; "slide" -> R.string.files_kind_slide; "video" -> R.string.files_kind_video
    "archive" -> R.string.files_kind_archive; "other" -> R.string.files_kind_other; else -> R.string.files_kind_all
}

/** Every file under [nodes], with the folder it sits in. */
private fun allFiles(nodes: List<TreeNode>, root: List<FileResponse>): List<Pair<FileResponse, String?>> {
    val out = root.map { it to null as String? }.toMutableList()
    fun walk(n: TreeNode) {
        n.files.orEmpty().forEach { out += it to n.name }
        n.children.orEmpty().forEach(::walk)
    }
    nodes.forEach(::walk)
    return out
}

/** Opens the file or folder in the web app; workspace members only. */
private fun webLink(app: AppContainer, ws: String, kind: String, id: String) = "${app.session.current.serverUrl}/files?ws=$ws&$kind=$id"

@Composable
fun FilesScreen() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    val uploads = rememberActions()
    val canManage = ws.can("files.manage")
    var trashOpen by rememberSaveable { mutableStateOf(false) }
    val tree = rememberQuery(ws.id, topics = setOf(Topic.FILES, Topic.PROJECTS, Topic.MODULES)) { app.api.getFileTree(ws.id) }
    val path = remember { mutableStateListOf<String>() }
    var newFolder by remember { mutableStateOf(false) }
    var fileMenu by remember { mutableStateOf<FileResponse?>(null) }
    var folderMenu by remember { mutableStateOf<TreeNode?>(null) }
    val currentFolderId = path.lastOrNull()
    var query by rememberSaveable { mutableStateOf("") }
    var kind by rememberSaveable { mutableStateOf("all") }
    val upload = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) uploads.run {
            val f = readPicked(ctx, uri)
            val (objectName, size) = app.presignAndUpload(ws.id, f)
            app.api.createFile(ws.id, CreateFileRequest(contentType = f.contentType, folderId = currentFolderId, name = f.name, objectName = objectName, sizeBytes = size))
            tree.refresh()
        }
    }
    if (trashOpen && canManage) return TrashScreen(ws.id, onChanged = { tree.refresh() }) { trashOpen = false }
    BackHandler(enabled = path.isNotEmpty()) { path.removeAt(path.lastIndex) }

    Scaffold(
        topBar = {
            KTopBar(
                stringResource(R.string.files_title), onBack = { if (path.isNotEmpty()) path.removeAt(path.lastIndex) else nav.back() },
                actions = {
                    if (canManage) {
                        IconButton(onClick = { trashOpen = true }) { Icon(Solar.Trash, stringResource(R.string.files_trash)) }
                        IconButton(onClick = { newFolder = true }) { Icon(Solar.AddFolder, stringResource(R.string.files_new_folder)) }
                        IconButton(onClick = { upload.launch("*/*") }, enabled = !uploads.busy) { Icon(Solar.Upload, stringResource(R.string.files_upload)) }
                    }
                },
            )
        },
        containerColor = K.colors.surface,
    ) { pad ->
        PullToRefreshBox(isRefreshing = tree.loading && tree.data != null, onRefresh = { tree.refresh() }, modifier = Modifier.padding(pad)) {
            QueryContent(tree) { t ->
                val node = currentFolderId?.let { findNode(t.folders.orEmpty(), it) }
                // Searching or filtering by type looks through every folder, like the web file manager.
                val searching = query.isNotBlank() || kind != "all"
                val q = query.trim().lowercase()
                val folders = when {
                    searching -> emptyList()
                    node == null -> t.folders.orEmpty()
                    else -> node.children.orEmpty()
                }
                val found = if (searching) allFiles(t.folders.orEmpty(), t.rootFiles.orEmpty()).filter { (f, _) ->
                    (q.isEmpty() || f.name.orEmpty().lowercase().contains(q)) && (kind == "all" || fileKind(f) == kind)
                } else emptyList()
                val files = if (searching) found.map { it.first } else if (node == null) t.rootFiles.orEmpty() else node.files.orEmpty()
                val folderOf = found.associate { it.first.id to it.second }
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
                    item {
                        SearchField(query, { query = it }, stringResource(R.string.files_search), Modifier.padding(start = 16.dp, end = 16.dp, top = 8.dp))
                        ChipRow(listOf("all") + FILE_KINDS, kind, label = { stringResource(kindRes(it)) }, onSelect = { kind = it })
                    }
                    if (!searching) item {
                        Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 8.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                            TextButton(onClick = { path.clear() }) { Text(stringResource(R.string.files_root)) }
                            path.forEachIndexed { i, id ->
                                Text("/", color = K.colors.inkFaint, modifier = Modifier.padding(top = 12.dp))
                                TextButton(onClick = { while (path.size > i + 1) path.removeAt(path.lastIndex) }) {
                                    Text(findNode(t.folders.orEmpty(), id)?.name.orEmpty(), maxLines = 1)
                                }
                            }
                        }
                        if (uploads.busy) Text(stringResource(R.string.common_uploading), color = K.colors.inkFaint, modifier = Modifier.padding(horizontal = 16.dp))
                    }
                    if (folders.isEmpty() && files.isEmpty()) item { EmptyState(stringResource(if (searching) R.string.files_no_results else R.string.files_empty), icon = Solar.Folder) }
                    items(folders, key = { "d" + it.id }) { f ->
                        ListRow(
                            f.name.orEmpty(),
                            subtitle = listOfNotNull(
                                stringResource(R.string.files_locked).takeIf { f.locked == true },
                                "${f.children.orEmpty().size + f.files.orEmpty().size}",
                            ).joinToString(" · "),
                            leading = { Icon(if (f.locked == true) Solar.FolderStar else Solar.Folder, null, tint = K.colors.amber.vivid) },
                            trailing = {
                                Row {
                                    if (f.isPublic == true) Pill(stringResource(R.string.files_public), K.colors.green)
                                    IconButton(onClick = { folderMenu = f }) { Icon(Solar.MenuDots, stringResource(R.string.common_more), tint = K.colors.inkFaint) }
                                }
                            },
                            onClick = { path.add(f.id.orEmpty()) },
                        )
                        KDivider(start = 56.dp)
                    }
                    items(files, key = { "f" + it.id }) { f ->
                        ListRow(
                            f.name.orEmpty(),
                            subtitle = listOfNotNull(folderOf[f.id], formatBytes(f.sizeBytes), fmtDate(f.updatedAt ?: f.createdAt)).joinToString(" · "),
                            leading = { Icon(Solar.File, null, tint = K.colors.accent) },
                            trailing = {
                                Row {
                                    if (f.isPublic == true) Icon(Solar.Global, stringResource(R.string.files_public), tint = K.colors.green.vivid, modifier = Modifier.padding(top = 12.dp))
                                    IconButton(onClick = { fileMenu = f }) { Icon(Solar.MenuDots, stringResource(R.string.common_more), tint = K.colors.inkFaint) }
                                }
                            },
                            onClick = { openUrl(ctx, f.url) },
                        )
                        KDivider(start = 56.dp)
                    }
                }
            }
        }
    }
    if (newFolder) TextFieldDialog(stringResource(R.string.files_new_folder), stringResource(R.string.common_name), onDismiss = { newFolder = false }) { name ->
        actions.run { app.api.createFolder(ws.id, CreateFolderRequest(name = name, parentId = currentFolderId)); tree.refresh() }
    }
    val ops = remember(actions, tree) { FileOps(actions) { tree.refresh() } }
    val all = tree.data?.folders.orEmpty()
    fileMenu?.let { f -> FileSheet(ws.id, f, canManage, all, ops) { fileMenu = null } }
    // Folders are listed only while browsing, so the open one is the parent.
    folderMenu?.let { f -> FolderSheet(ws.id, f, currentFolderId, canManage, all, ops) { folderMenu = null } }
}

/** The screen's own actions, for its sheets: what a sheet starts goes on, and reports, after it closes. */
private class FileOps(val actions: Actions, val refresh: () -> Unit)

/** Folders to move into, with the path above each. A folder cannot go into itself or anything below it. */
private fun moveTargets(nodes: List<TreeNode>, moving: String?, path: List<String> = emptyList()): List<SheetOption<String>> = nodes.flatMap { n ->
    if (n.id == null || n.id == moving) emptyList()
    else listOf(SheetOption(n.id, n.name.orEmpty(), { Icon(Solar.Folder, null, tint = K.colors.amber.vivid) }, path.joinToString(" / ").ifEmpty { null })) +
        moveTargets(n.children.orEmpty(), moving, path + n.name.orEmpty())
}

@Composable
private fun MoveSheet(folders: List<TreeNode>, current: String?, moving: String?, onDismiss: () -> Unit, onPick: (String) -> Unit) {
    val root = SheetOption("", stringResource(R.string.files_root), { Icon(Solar.Folder, null, tint = K.colors.inkFaint) })
    OptionsSheet(stringResource(R.string.files_move), listOf(root) + moveTargets(folders, moving), selected = current.orEmpty(), onDismiss = onDismiss, onSelect = onPick)
}

@Composable
private fun FileSheet(ws: String, f: FileResponse, canManage: Boolean, folders: List<TreeNode>, ops: FileOps, onDismiss: () -> Unit) {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val res = LocalResources.current
    val actions = rememberActions()
    val id = f.id.orEmpty()
    var renaming by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf(false) }
    var moving by remember { mutableStateOf(false) }
    val versions = rememberQuery(f.id) { runCatching { app.api.listFileVersions(ws, id) }.getOrDefault(emptyList()) }
    val newVersion = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) actions.run {
            val picked = readPicked(ctx, uri)
            val (objectName, size) = app.presignAndUpload(ws, picked)
            app.api.addFileVersion(ws, id, CreateVersionRequest(contentType = picked.contentType, objectName = objectName, sizeBytes = size))
            versions.refresh(); ops.refresh()
        }
    }
    /** Closes the sheet and runs [block]. */
    fun act(message: Int? = null, block: suspend () -> Unit) {
        onDismiss()
        ops.actions.run(successMessage = message?.let(res::getString)) { block(); ops.refresh() }
    }
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.verticalScroll(rememberScrollState()).navigationBarsPadding().padding(bottom = 12.dp)) {
            Text(f.name.orEmpty(), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
            f.createdByName?.takeIf { it.isNotBlank() }?.let {
                Text(stringResource(R.string.files_uploader) + ": " + it, style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint, modifier = Modifier.padding(horizontal = 16.dp).padding(bottom = 8.dp))
            }
            ListRow(stringResource(R.string.common_open), leading = { Icon(Solar.File, null) }, onClick = { openUrl(ctx, f.url) })
            ListRow(stringResource(R.string.files_copy_link), leading = { Icon(Solar.Link, null) }, onClick = {
                onDismiss()
                ops.actions.run(successMessage = res.getString(R.string.files_link_copied)) { copyText(ctx, webLink(app, ws, "file", id)) }
            })
            if (canManage) ListRow(stringResource(R.string.files_copy_direct_link), leading = { Icon(Solar.Global, null) }, onClick = {
                onDismiss()
                ops.actions.run(successMessage = res.getString(R.string.files_direct_link_copied)) { copyText(ctx, f.url.orEmpty()) }
            })
            ListRow(stringResource(R.string.files_share), leading = { Icon(Solar.Download, null) }, onClick = {
                onDismiss()
                ops.actions.run {
                    val file = shareableFile(ctx, f.name.orEmpty())
                    app.client.downloadTo(f.url.orEmpty(), file)
                    shareFile(ctx, file, f.name.orEmpty(), f.contentType?.ifBlank { null } ?: "application/octet-stream")
                }
            })
            if (canManage) {
                ListRow(stringResource(R.string.common_rename), leading = { Icon(Solar.Pen, null) }, onClick = { renaming = true })
                ListRow(stringResource(R.string.files_move), leading = { Icon(Solar.Folder, null) }, onClick = { moving = true })
                ListRow(stringResource(R.string.files_duplicate), leading = { Icon(Solar.Copy, null) }, onClick = { act(R.string.files_duplicated) { app.api.copyFile(ws, id) } })
                ListRow(
                    stringResource(if (f.isPublic == true) R.string.files_make_private else R.string.files_make_public),
                    leading = { Icon(if (f.isPublic == true) Solar.Lock else Solar.Global, null) },
                    onClick = { act { app.api.updateFile(ws, id, UpdateFileRequest(isPublic = f.isPublic != true)) } },
                )
                ListRow(
                    stringResource(if (actions.busy) R.string.common_uploading else R.string.files_new_version),
                    leading = { Icon(Solar.Upload, null) }, onClick = { if (!actions.busy) newVersion.launch("*/*") },
                )
                ListRow(stringResource(R.string.common_delete), leading = { Icon(Solar.Trash, null, tint = K.colors.danger) }, onClick = { deleting = true })
            }
            val v = versions.data.orEmpty()
            if (v.isNotEmpty()) {
                Text(stringResource(R.string.files_versions), style = MaterialTheme.typography.labelMedium, color = K.colors.inkFaint, modifier = Modifier.padding(start = 16.dp, top = 8.dp))
                v.forEach { ver ->
                    ListRow(
                        fmtDate(ver.createdAt), subtitle = listOfNotNull(formatBytes(ver.sizeBytes), ver.createdByName?.ifBlank { null }).joinToString(" · "),
                        trailing = {
                            if (ver.isCurrent == true) Pill(stringResource(R.string.files_current), K.colors.green)
                            else if (canManage) TextButton(onClick = { act(R.string.files_restored) { app.api.restoreFileVersion(ws, id, ver.id.orEmpty()) } }) {
                                Text(stringResource(R.string.files_restore))
                            }
                        },
                        onClick = { openUrl(ctx, ver.url) },
                    )
                }
            }
        }
    }
    if (renaming) TextFieldDialog(stringResource(R.string.common_rename), stringResource(R.string.common_name), f.name.orEmpty(), onDismiss = { renaming = false }) {
        act { app.api.updateFile(ws, id, UpdateFileRequest(name = it)) }
    }
    if (moving) MoveSheet(folders, f.folderId, null, onDismiss = { moving = false }) { target ->
        act(R.string.files_moved) { app.api.updateFile(ws, id, UpdateFileRequest(folderId = target)) }
    }
    if (deleting) ConfirmDialog(
        stringResource(R.string.files_trash_note), title = f.name, onDismiss = { deleting = false },
        onConfirm = { act(R.string.files_moved_to_trash) { app.api.deleteFile(ws, id) } },
    )
}

@Composable
private fun FolderSheet(ws: String, f: TreeNode, parentId: String?, canManage: Boolean, folders: List<TreeNode>, ops: FileOps, onDismiss: () -> Unit) {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val res = LocalResources.current
    val id = f.id.orEmpty()
    var renaming by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf(false) }
    var moving by remember { mutableStateOf(false) }
    fun act(message: Int? = null, block: suspend () -> Unit) {
        onDismiss()
        ops.actions.run(successMessage = message?.let(res::getString)) { block(); ops.refresh() }
    }
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
            Text(f.name.orEmpty(), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
            ListRow(stringResource(R.string.files_copy_link), leading = { Icon(Solar.Link, null) }, onClick = {
                onDismiss()
                ops.actions.run(successMessage = res.getString(R.string.files_link_copied)) { copyText(ctx, webLink(app, ws, "folder", id)) }
            })
            if (canManage) {
                ListRow(
                    stringResource(if (f.isPublic == true) R.string.files_make_private else R.string.files_make_public),
                    leading = { Icon(if (f.isPublic == true) Solar.Lock else Solar.Global, null) },
                    onClick = { act { app.api.updateFolder(ws, id, UpdateFolderRequest(isPublic = f.isPublic != true)) } },
                )
                if (f.locked != true) {
                    ListRow(stringResource(R.string.common_rename), leading = { Icon(Solar.Pen, null) }, onClick = { renaming = true })
                    ListRow(stringResource(R.string.files_move), leading = { Icon(Solar.Folder, null) }, onClick = { moving = true })
                    ListRow(stringResource(R.string.common_delete), leading = { Icon(Solar.Trash, null, tint = K.colors.danger) }, onClick = { deleting = true })
                }
            }
        }
    }
    if (renaming) TextFieldDialog(stringResource(R.string.common_rename), stringResource(R.string.common_name), f.name.orEmpty(), onDismiss = { renaming = false }) {
        act { app.api.updateFolder(ws, id, UpdateFolderRequest(name = it)) }
    }
    if (moving) MoveSheet(folders, parentId, id, onDismiss = { moving = false }) { target ->
        act(R.string.files_moved) { app.api.updateFolder(ws, id, UpdateFolderRequest(parentId = target)) }
    }
    if (deleting) ConfirmDialog(
        stringResource(R.string.files_delete_folder_confirm) + " " + stringResource(R.string.files_trash_note), title = f.name, onDismiss = { deleting = false },
        onConfirm = { act(R.string.files_moved_to_trash) { app.api.deleteFolder(ws, id) } },
    )
}

/** Deleted files and folders: restore them or delete them for good. */
@Composable
private fun TrashScreen(ws: String, onChanged: () -> Unit, onBack: () -> Unit) {
    val app = LocalApp.current
    val res = LocalResources.current
    val actions = rememberActions()
    val trash = rememberQuery(ws, topics = setOf(Topic.FILES)) { app.api.listFileTrash(ws) }
    var purging by remember { mutableStateOf<List<TrashItemResponse>?>(null) }
    fun request(items: List<TrashItemResponse>) = TrashRequest(
        fileIds = items.filter { it.kind == "file" }.mapNotNull { it.id },
        folderIds = items.filter { it.kind == "folder" }.mapNotNull { it.id },
    )
    BackHandler(onBack = onBack)
    Scaffold(
        topBar = {
            KTopBar(stringResource(R.string.files_trash), onBack = onBack, actions = {
                if (trash.data.orEmpty().isNotEmpty()) TextButton(onClick = { purging = trash.data }, enabled = !actions.busy) {
                    Text(stringResource(R.string.files_empty_trash), color = K.colors.danger)
                }
            })
        },
        containerColor = K.colors.surface,
    ) { pad ->
        PullToRefreshBox(isRefreshing = trash.loading && trash.data != null, onRefresh = { trash.refresh() }, modifier = Modifier.padding(pad)) {
            QueryContent(trash) { items ->
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
                    if (items.isEmpty()) item { EmptyState(stringResource(R.string.files_trash_empty), icon = Solar.Trash) }
                    items(items, key = { it.id.orEmpty() }) { it ->
                        val folder = it.kind == "folder"
                        ListRow(
                            it.name.orEmpty(),
                            subtitle = listOfNotNull(
                                it.location?.ifBlank { null } ?: stringResource(R.string.files_root),
                                if (folder) pluralStringResource(R.plurals.files_count, it.fileCount ?: 0, it.fileCount ?: 0) else null,
                                formatBytes(it.sizeBytes),
                            ).joinToString(" · ") + "\n" + stringResource(R.string.files_deleted_by) + ": " +
                                listOfNotNull(it.deletedByName?.ifBlank { null } ?: "—", fmtDate(it.deletedAt)).joinToString(" · "),
                            leading = { Icon(if (folder) Solar.Folder else Solar.File, null, tint = if (folder) K.colors.amber.vivid else K.colors.accent) },
                            trailing = {
                                Row {
                                    TextButton(enabled = !actions.busy, onClick = {
                                        actions.run(successMessage = res.getString(R.string.files_restored)) { app.api.restoreFileTrash(ws, request(listOf(it))); trash.refresh(); onChanged() }
                                    }) { Text(stringResource(R.string.files_restore)) }
                                    IconButton(enabled = !actions.busy, onClick = { purging = listOf(it) }) {
                                        Icon(Solar.Trash, stringResource(R.string.files_delete_forever), tint = K.colors.inkFaint)
                                    }
                                }
                            },
                        )
                        KDivider(start = 56.dp)
                    }
                }
            }
        }
    }
    purging?.let { items ->
        ConfirmDialog(
            stringResource(R.string.files_purge_note),
            title = if (items.size == 1) items[0].name else stringResource(R.string.files_empty_trash),
            confirmLabel = stringResource(R.string.files_delete_forever),
            onDismiss = { purging = null },
            onConfirm = { actions.run { app.api.purgeFileTrash(ws, request(items)); trash.refresh() } },
        )
    }
}
