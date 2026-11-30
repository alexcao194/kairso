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

@Composable
fun FilesScreen() {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val nav = LocalNav.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    val tree = rememberQuery(ws.id, topics = setOf(Topic.FILES, Topic.PROJECTS, Topic.MODULES)) { app.api.getFileTree(ws.id) }
    val path = remember { mutableStateListOf<String>() }
    var newFolder by remember { mutableStateOf(false) }
    var fileMenu by remember { mutableStateOf<FileResponse?>(null) }
    var folderMenu by remember { mutableStateOf<TreeNode?>(null) }
    val currentFolderId = path.lastOrNull()
    val upload = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) actions.run {
            val f = readPicked(ctx, uri)
            val (objectName, size) = app.presignAndUpload(ws.id, f)
            app.api.createFile(ws.id, CreateFileRequest(contentType = f.contentType, folderId = currentFolderId, name = f.name, objectName = objectName, sizeBytes = size))
            tree.refresh()
        }
    }
    BackHandler(enabled = path.isNotEmpty()) { path.removeAt(path.lastIndex) }

    Scaffold(
        topBar = {
            KTopBar(
                stringResource(R.string.files_title), onBack = { if (path.isNotEmpty()) path.removeAt(path.lastIndex) else nav.back() },
                actions = {
                    IconButton(onClick = { newFolder = true }) { Icon(Solar.AddFolder, stringResource(R.string.files_new_folder)) }
                    IconButton(onClick = { upload.launch("*/*") }, enabled = !actions.busy) { Icon(Solar.Upload, stringResource(R.string.files_upload)) }
                },
            )
        },
        containerColor = K.colors.surface,
    ) { pad ->
        PullToRefreshBox(isRefreshing = tree.loading && tree.data != null, onRefresh = { tree.refresh() }, modifier = Modifier.padding(pad)) {
            QueryContent(tree) { t ->
                val node = currentFolderId?.let { findNode(t.folders.orEmpty(), it) }
                val folders = if (node == null) t.folders.orEmpty() else node.children.orEmpty()
                val files = if (node == null) t.rootFiles.orEmpty() else node.files.orEmpty()
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
                    item {
                        Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 8.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                            TextButton(onClick = { path.clear() }) { Text(stringResource(R.string.files_root)) }
                            path.forEachIndexed { i, id ->
                                Text("/", color = K.colors.inkFaint, modifier = Modifier.padding(top = 12.dp))
                                TextButton(onClick = { while (path.size > i + 1) path.removeAt(path.lastIndex) }) {
                                    Text(findNode(t.folders.orEmpty(), id)?.name.orEmpty(), maxLines = 1)
                                }
                            }
                        }
                        if (actions.busy) Text(stringResource(R.string.common_uploading), color = K.colors.inkFaint, modifier = Modifier.padding(horizontal = 16.dp))
                    }
                    if (folders.isEmpty() && files.isEmpty()) item { EmptyState(stringResource(R.string.files_empty), icon = Solar.Folder) }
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
                            subtitle = "${formatBytes(f.sizeBytes)} · ${fmtDate(f.updatedAt ?: f.createdAt)}",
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
    fileMenu?.let { f -> FileSheet(ws.id, f, onDismiss = { fileMenu = null }) { tree.refresh() } }
    folderMenu?.let { f -> FolderSheet(ws.id, f, onDismiss = { folderMenu = null }) { tree.refresh() } }
}

@Composable
private fun FileSheet(ws: String, f: FileResponse, onDismiss: () -> Unit, onChanged: () -> Unit) {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    var renaming by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf(false) }
    val versions = rememberQuery(f.id) { runCatching { app.api.listFileVersions(ws, f.id.orEmpty()) }.getOrDefault(emptyList()) }
    val newVersion = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) actions.run {
            val picked = readPicked(ctx, uri)
            val (objectName, size) = app.presignAndUpload(ws, picked)
            app.api.addFileVersion(ws, f.id.orEmpty(), CreateVersionRequest(contentType = picked.contentType, objectName = objectName, sizeBytes = size))
            versions.refresh(); onChanged()
        }
    }
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
            Text(f.name.orEmpty(), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
            ListRow(stringResource(R.string.common_open), onClick = { openUrl(ctx, f.url) })
            ListRow(stringResource(R.string.common_rename), onClick = { renaming = true })
            ListRow(
                stringResource(if (f.isPublic == true) R.string.files_make_private else R.string.files_make_public),
                leading = { Icon(if (f.isPublic == true) Solar.Lock else Solar.Global, null) },
                onClick = { actions.run { app.api.updateFile(ws, f.id.orEmpty(), UpdateFileRequest(isPublic = f.isPublic != true)); onChanged(); onDismiss() } },
            )
            ListRow(stringResource(R.string.files_new_version), leading = { Icon(Solar.Upload, null) }, onClick = { newVersion.launch("*/*") })
            val v = versions.data.orEmpty()
            if (v.isNotEmpty()) {
                Text(stringResource(R.string.files_versions), style = MaterialTheme.typography.labelMedium, color = K.colors.inkFaint, modifier = Modifier.padding(start = 16.dp, top = 8.dp))
                v.forEach { ver ->
                    ListRow(
                        fmtDate(ver.createdAt), subtitle = formatBytes(ver.sizeBytes),
                        trailing = {
                            TextButton(onClick = { actions.run { app.api.restoreFileVersion(ws, f.id.orEmpty(), ver.id.orEmpty()); onChanged(); onDismiss() } }) {
                                Text(stringResource(R.string.files_restore))
                            }
                        },
                        onClick = { openUrl(ctx, ver.url) },
                    )
                }
            }
            ListRow(stringResource(R.string.common_delete), onClick = { deleting = true })
        }
    }
    if (renaming) TextFieldDialog(stringResource(R.string.common_rename), stringResource(R.string.common_name), f.name.orEmpty(), onDismiss = { renaming = false }) {
        actions.run { app.api.updateFile(ws, f.id.orEmpty(), UpdateFileRequest(name = it)); onChanged(); onDismiss() }
    }
    if (deleting) ConfirmDialog(stringResource(R.string.common_confirm_delete), onDismiss = { deleting = false }, onConfirm = {
        actions.run { app.api.deleteFile(ws, f.id.orEmpty()); onChanged(); onDismiss() }
    })
}

@Composable
private fun FolderSheet(ws: String, f: TreeNode, onDismiss: () -> Unit, onChanged: () -> Unit) {
    val app = LocalApp.current
    val actions = rememberActions()
    var renaming by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf(false) }
    val locked = f.locked == true
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
            Text(f.name.orEmpty(), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
            ListRow(
                stringResource(if (f.isPublic == true) R.string.files_make_private else R.string.files_make_public),
                onClick = { actions.run { app.api.updateFolder(ws, f.id.orEmpty(), UpdateFolderRequest(isPublic = f.isPublic != true)); onChanged(); onDismiss() } },
            )
            if (!locked) {
                ListRow(stringResource(R.string.common_rename), onClick = { renaming = true })
                ListRow(stringResource(R.string.common_delete), onClick = { deleting = true })
            }
        }
    }
    if (renaming) TextFieldDialog(stringResource(R.string.common_rename), stringResource(R.string.common_name), f.name.orEmpty(), onDismiss = { renaming = false }) {
        actions.run { app.api.updateFolder(ws, f.id.orEmpty(), UpdateFolderRequest(name = it)); onChanged(); onDismiss() }
    }
    if (deleting) ConfirmDialog(stringResource(R.string.files_delete_folder_confirm), onDismiss = { deleting = false }, onConfirm = {
        actions.run { app.api.deleteFolder(ws, f.id.orEmpty()); onChanged(); onDismiss() }
    })
}
