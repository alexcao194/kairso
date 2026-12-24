package com.kairso.app.data.update

import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.core.content.FileProvider
import androidx.core.content.edit
import com.kairso.app.BuildConfig
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File
import java.io.IOException
import java.security.MessageDigest

/** A newer APK published on GitHub Releases. */
@Serializable
data class AppUpdate(val versionName: String, val versionCode: Int, val url: String, val size: Long, val sha256: String? = null)

sealed interface UpdateState {
    data object Idle : UpdateState
    data class Downloading(val percent: Int) : UpdateState
    data object Ready : UpdateState
    data object Failed : UpdateState
}

@Serializable
internal data class GhRelease(val draft: Boolean = false, val prerelease: Boolean = false, val assets: List<GhAsset> = emptyList())

@Serializable
internal data class GhAsset(val name: String = "", val size: Long = 0, val digest: String? = null, val browser_download_url: String = "")

private val apkName = Regex("""kairso-(\d+(?:\.\d+)*)-(\d+)\.apk""")

/**
 * The newest APK among [releases]. Its version comes from the file name (`kairso-<name>-<code>.apk`):
 * a release can ship without mobile builds, so the release's own tag says nothing about the app.
 */
internal fun newestApk(releases: List<GhRelease>): AppUpdate? = releases
    .filter { !it.draft && !it.prerelease }
    .flatMap { it.assets }
    .mapNotNull { a ->
        val m = apkName.matchEntire(a.name) ?: return@mapNotNull null
        val code = m.groupValues[2].toIntOrNull() ?: return@mapNotNull null
        if (!a.browser_download_url.startsWith("https://")) return@mapNotNull null
        AppUpdate(m.groupValues[1], code, a.browser_download_url, a.size, a.digest?.removePrefix("sha256:"))
    }
    .maxByOrNull { it.versionCode }

/**
 * Finds a newer APK on GitHub Releases, downloads it and hands it to Android's installer. Android
 * asks the user to confirm, and refuses an APK that isn't signed with this app's own key.
 */
class AppUpdater(private val context: Context, private val http: OkHttpClient, private val json: Json) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val prefs = context.getSharedPreferences("kairso_update", Context.MODE_PRIVATE)
    private val dir = File(context.cacheDir, "updates")

    private val _available = MutableStateFlow(
        prefs.getString(KEY_LATEST, null)?.let { runCatching { json.decodeFromString<AppUpdate>(it) }.getOrNull() }?.takeIf(::isNewer),
    )
    /** The newer version, or null when the app is up to date. */
    val available: StateFlow<AppUpdate?> = _available

    private val _state = MutableStateFlow<UpdateState>(UpdateState.Idle)
    val state: StateFlow<UpdateState> = _state

    private fun isNewer(u: AppUpdate) = u.versionCode > BuildConfig.VERSION_CODE

    /** Debug builds have another signing key, and a copy from Google Play is updated by Google Play. */
    private val enabled = !BuildConfig.DEBUG && installer() != "com.android.vending"

    private fun installer(): String? = runCatching {
        if (Build.VERSION.SDK_INT >= 30) context.packageManager.getInstallSourceInfo(context.packageName).installingPackageName
        else @Suppress("DEPRECATION") context.packageManager.getInstallerPackageName(context.packageName)
    }.getOrNull()

    /** Looks for a new version, at most once every [CHECK_EVERY_MS]. Failures are silent: the next check retries. */
    fun check() {
        val now = System.currentTimeMillis()
        if (!enabled || now - prefs.getLong(KEY_CHECKED, 0) in 0 until CHECK_EVERY_MS) return
        prefs.edit { putLong(KEY_CHECKED, now) }
        scope.launch {
            try {
                val req = Request.Builder().url(RELEASES_URL).header("Accept", "application/vnd.github+json").build()
                val newest = http.newCall(req).execute().use { r ->
                    if (!r.isSuccessful) throw IOException("HTTP ${r.code}")
                    newestApk(json.decodeFromString<List<GhRelease>>(r.body.string()))
                }?.takeIf(::isNewer)
                prefs.edit { putString(KEY_LATEST, newest?.let { json.encodeToString(it) }) }
                if (newest == null) dir.deleteRecursively()
                if (newest != _available.value && _state.value !is UpdateState.Downloading) _state.value = UpdateState.Idle
                _available.value = newest
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                prefs.edit { remove(KEY_CHECKED) }
            }
        }
    }

    /** Downloads the new version and opens the installer; opens it right away when already downloaded. */
    @Synchronized
    fun update() {
        val u = _available.value ?: return
        when (_state.value) {
            is UpdateState.Downloading -> return
            UpdateState.Ready -> if (file(u).exists()) { install(file(u)); return }
            else -> Unit
        }
        _state.value = UpdateState.Downloading(0)
        scope.launch {
            try {
                download(u)
                _state.value = UpdateState.Ready
                install(file(u))
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                _state.value = UpdateState.Failed
            }
        }
    }

    private fun file(u: AppUpdate) = File(dir, "kairso-${u.versionCode}.apk")

    private fun download(u: AppUpdate) {
        dir.deleteRecursively()
        dir.mkdirs()
        val part = File(dir, "download.part")
        val sha = MessageDigest.getInstance("SHA-256")
        http.newCall(Request.Builder().url(u.url).build()).execute().use { r ->
            if (!r.isSuccessful) throw IOException("HTTP ${r.code}")
            val total = r.body.contentLength().takeIf { it > 0 } ?: u.size
            r.body.byteStream().use { input ->
                part.outputStream().use { out ->
                    val buf = ByteArray(64 * 1024)
                    var done = 0L
                    while (true) {
                        val n = input.read(buf)
                        if (n < 0) break
                        out.write(buf, 0, n)
                        sha.update(buf, 0, n)
                        done += n
                        if (total > 0) _state.value = UpdateState.Downloading((done * 100 / total).toInt().coerceIn(0, 100))
                    }
                }
            }
        }
        val hex = sha.digest().joinToString("") { "%02x".format(it) }
        if (u.sha256 != null && !hex.equals(u.sha256, ignoreCase = true)) throw IOException("checksum mismatch")
        if (!part.renameTo(file(u))) throw IOException("cannot save the APK")
    }

    private fun install(apk: File) {
        val uri = FileProvider.getUriForFile(context, "${context.packageName}.files", apk)
        val open = Intent(Intent.ACTION_VIEW)
            .setDataAndType(uri, "application/vnd.android.package-archive")
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
        // In the background Android ignores this; the row then says "tap to install".
        runCatching { context.startActivity(open) }
    }

    private companion object {
        const val RELEASES_URL = "https://api.github.com/repos/alexcao194/kairso/releases?per_page=15"
        const val CHECK_EVERY_MS = 6 * 60 * 60 * 1000L
        const val KEY_LATEST = "latest"
        const val KEY_CHECKED = "checked_at"
    }
}
