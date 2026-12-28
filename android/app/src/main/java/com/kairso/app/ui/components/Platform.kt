package com.kairso.app.ui.components

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import androidx.core.net.toUri
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withLink
import androidx.compose.ui.text.withStyle
import androidx.core.content.FileProvider
import com.kairso.app.ui.theme.K
import java.io.File

fun openUrl(context: Context, url: String?) {
    if (url.isNullOrBlank()) return
    runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, url.toUri()).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
}

fun copyText(context: Context, text: String) {
    val cm = context.getSystemService(ClipboardManager::class.java)
    cm.setPrimaryClip(ClipData.newPlainText("Kairso", text))
}

/** Save [bytes] to the cache and open the share sheet (PDF / Excel exports). */
fun shareBytes(context: Context, bytes: ByteArray, fileName: String, mime: String) {
    val file = shareableFile(context, fileName)
    file.writeBytes(bytes)
    shareFile(context, file, fileName, mime)
}

/** Where a file has to be for [shareFile] to hand it to other apps. */
fun shareableFile(context: Context, fileName: String): File {
    val dir = File(context.cacheDir, "exports").apply { mkdirs() }
    return File(dir, fileName.replace(Regex("[\\\\/:*?\"<>|]"), "_"))
}

fun shareFile(context: Context, file: File, fileName: String, mime: String) {
    val uri = FileProvider.getUriForFile(context, "${context.packageName}.files", file)
    val send = Intent(Intent.ACTION_SEND).setType(mime).putExtra(Intent.EXTRA_STREAM, uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
    context.startActivity(Intent.createChooser(send, fileName).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
}

private val mentionRe = Regex("@\\[([^\\]]+)]\\(([^)]+)\\)")

/** Mention tokens `@[Name](userId)` → `@Name`, for previews. */
fun plainText(md: String?): String = md.orEmpty()
    .replace(mentionRe) { "@" + it.groupValues[1] }
    .replace(Regex("[*_`#>]+"), "")
    .replace(Regex("!\\[[^\\]]*]\\([^)]*\\)"), "")
    .replace(Regex("\\[([^\\]]+)]\\([^)]*\\)"), "$1")
    .trim()

/**
 * Light Markdown for comments and descriptions: mentions, **bold**, `code`
 * and links. Content is always shown as text, never as HTML.
 */
@Composable
fun MarkdownText(md: String?, modifier: Modifier = Modifier) {
    val accent = K.colors.accentInk
    val text = md.orEmpty().replace(mentionRe) { "\u0001" + it.groupValues[1] + "\u0002" }
    val annotated: AnnotatedString = buildAnnotatedString {
        var i = 0
        val tokens = Regex("\u0001([^\u0002]+)\u0002|\\*\\*([^*]+)\\*\\*|`([^`]+)`|\\[([^\\]]+)]\\((https?://[^)]+)\\)|(https?://\\S+)")
        for (m in tokens.findAll(text)) {
            append(text.substring(i, m.range.first))
            val g = m.groupValues
            when {
                g[1].isNotEmpty() -> withStyle(SpanStyle(color = accent, fontWeight = FontWeight.SemiBold)) { append("@" + g[1]) }
                g[2].isNotEmpty() -> withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(g[2]) }
                g[3].isNotEmpty() -> withStyle(SpanStyle(fontFamily = FontFamily.Monospace)) { append(g[3]) }
                g[4].isNotEmpty() -> withLink(LinkAnnotation.Url(g[5], TextLinkStyles(SpanStyle(color = accent)))) { append(g[4]) }
                g[6].isNotEmpty() -> withLink(LinkAnnotation.Url(g[6], TextLinkStyles(SpanStyle(color = accent)))) { append(g[6]) }
            }
            i = m.range.last + 1
        }
        append(text.substring(i))
    }
    Text(annotated, modifier = modifier, style = LocalTextStyle.current)
}
