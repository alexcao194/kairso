package com.kairso.app.data.api

import com.kairso.app.data.session.SessionStore
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import kotlinx.serialization.serializer
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import java.net.URLEncoder
import java.util.Base64

/** An API call that failed; [message] is the server's error text when it sent one. */
class ApiException(val status: Int, message: String) : Exception(message)

/**
 * Talks to the Kairso REST API through the web app's signing proxy
 * (`<server>/api/proxy/...`), so the HMAC app secret never ships in the app.
 * Adds the bearer token, refreshes it when it is about to expire or the server
 * answers 401, and decodes JSON with kotlinx.serialization.
 */
class ApiClient(
    @PublishedApi internal val session: SessionStore,
    val okHttp: OkHttpClient,
    val json: Json,
    private val connId: String,
    /** The language on screen, so the server answers and names files in it. */
    private val language: () -> String,
) {
    private val refreshLock = Mutex()
    private val jsonType = "application/json; charset=utf-8".toMediaType()

    fun seg(value: String): String = URLEncoder.encode(value, "UTF-8").replace("+", "%20")

    inline fun <reified T> encode(body: T): String = json.encodeToString(serializer<T>(), body)

    suspend inline fun <reified T> send(method: String, path: String, query: List<Pair<String, Any?>>, body: String?): T {
        val text = execute(method, path, query, body).use { it.body.string() }
        if (T::class == Unit::class) return Unit as T
        return json.decodeFromString(serializer<T>(), text.ifBlank { "null" })
    }

    suspend fun sendUnit(method: String, path: String, query: List<Pair<String, Any?>>, body: String?) {
        execute(method, path, query, body).close()
    }

    suspend fun sendBytes(method: String, path: String, query: List<Pair<String, Any?>>, body: String?): ByteArray =
        execute(method, path, query, body).use { it.body.bytes() }

    /** PATCH/PUT with a hand-built body, for fields that must be sent as an explicit `null` to clear them. */
    suspend fun sendRaw(method: String, path: String, body: JsonObject) {
        execute(method, path, emptyList(), body.toString()).close()
    }

    /** Upload bytes to a presigned object-storage URL (no auth header, no proxy). */
    suspend fun uploadToPresigned(url: String, method: String?, bytes: ByteArray, contentType: String, fileName: String) = withContext(Dispatchers.IO) {
        val ascii = fileName.replace('"', '\'').map { if (it.code in 0x20..0x7E) it else '_' }.joinToString("")
        val req = Request.Builder().url(url).method(method?.ifBlank { null } ?: "PUT", bytes.toRequestBody(contentType.toMediaType()))
            .header("Content-Type", contentType)
            .header("Content-Disposition", "inline; filename=\"$ascii\"; filename*=UTF-8''${seg(fileName)}")
            .build()
        okHttp.newCall(req).execute().use { if (!it.isSuccessful) throw ApiException(it.code, "Upload failed (${it.code})") }
    }

    /** Download any URL (presigned file links). */
    suspend fun download(url: String): ByteArray = withContext(Dispatchers.IO) {
        okHttp.newCall(Request.Builder().url(url).build()).execute().use {
            if (!it.isSuccessful) throw ApiException(it.code, "Download failed (${it.code})")
            it.body.bytes()
        }
    }

    /** Like [download], straight to [file]: for files that may not fit in memory. */
    suspend fun downloadTo(url: String, file: java.io.File): Unit = withContext(Dispatchers.IO) {
        okHttp.newCall(Request.Builder().url(url).build()).execute().use { r ->
            if (!r.isSuccessful) throw ApiException(r.code, "Download failed (${r.code})")
            file.outputStream().use { out -> r.body.byteStream().copyTo(out) }
        }
    }

    fun url(path: String, query: List<Pair<String, Any?>> = emptyList()): HttpUrl {
        val base = (session.current.serverUrl.trimEnd('/') + "/api/proxy" + path).toHttpUrl().newBuilder()
        for ((k, v) in query) {
            if (v == null || (v is String && v.isEmpty())) continue
            base.addQueryParameter(k, if (v is List<*>) v.joinToString(",") else v.toString())
        }
        return base.build()
    }

    @PublishedApi
    internal suspend fun execute(method: String, path: String, query: List<Pair<String, Any?>>, body: String?, retried: Boolean = false): Response {
        // Sign-in calls need no session; these two act on the signed-in account.
        val needsSession = path == "/v1/auth/account" || path == "/v1/auth/password/change"
        val isAuthCall = path.startsWith("/v1/auth/") && !needsSession || path.startsWith("/public/")
        val s = session.current
        var bearer: String? = null
        if (!isAuthCall) {
            bearer = s.apiKey ?: s.accessToken?.let { token ->
                if (isExpired(token)) refresh(token) else token
            } ?: throw ApiException(401, "Not signed in")
        }
        val req = Request.Builder().url(url(path, query))
            .method(method, body?.toRequestBody(jsonType) ?: if (method in setOf("POST", "PUT", "PATCH")) "{}".toRequestBody(jsonType) else null)
            .header("Accept", "application/json")
            .header("Accept-Language", language())
            .header("X-Conn-Id", connId)
            .apply { bearer?.let { header("Authorization", "Bearer $it") } }
            .build()
        val resp = withContext(Dispatchers.IO) { okHttp.newCall(req).execute() }
        if (resp.code == 401 && !isAuthCall && !retried && s.apiKey == null) {
            resp.close()
            refresh(bearer ?: "", force = true) ?: throw ApiException(401, "Session expired")
            return execute(method, path, query, body, retried = true)
        }
        if (!resp.isSuccessful) {
            val text = resp.use { it.body.string() }
            val msg = runCatching { json.parseToJsonElement(text).jsonObject["error"]?.jsonPrimitive?.content }.getOrNull()
            if (resp.code == 401 && !isAuthCall) session.signalExpired()
            throw ApiException(resp.code, msg ?: text.take(200).ifBlank { "HTTP ${resp.code}" })
        }
        return resp
    }

    /** Exchange the refresh token for a new pair; concurrent callers share one refresh. */
    private suspend fun refresh(staleToken: String, force: Boolean = false): String? = refreshLock.withLock {
        val now = session.current
        // Another caller already refreshed while we waited.
        if (now.accessToken != null && now.accessToken != staleToken && !isExpired(now.accessToken)) return now.accessToken
        if (!force && now.accessToken != null && !isExpired(now.accessToken)) return now.accessToken
        val refreshToken = now.refreshToken ?: run { session.signalExpired(); return null }
        val req = Request.Builder().url(url("/v1/auth/refresh"))
            .post("""{"refreshToken":${json.encodeToString(serializer<String>(), refreshToken)}}""".toRequestBody(jsonType))
            .header("Accept", "application/json").build()
        val ok = runCatching {
            withContext(Dispatchers.IO) { okHttp.newCall(req).execute() }.use { r ->
                if (!r.isSuccessful) null else json.parseToJsonElement(r.body.string()).jsonObject
            }
        }.getOrNull()
        val access = ok?.get("accessToken")?.jsonPrimitive?.content
        if (access == null) {
            session.signalExpired()
            return null
        }
        session.setTokens(access, ok["refreshToken"]?.jsonPrimitive?.content ?: refreshToken)
        access
    }

    companion object {
        fun isExpired(token: String, skewSeconds: Long = 30): Boolean = runCatching {
            val payload = token.split(".")[1]
            val decoded = String(Base64.getUrlDecoder().decode(payload.padEnd((payload.length + 3) / 4 * 4, '=')))
            val exp = Json.parseToJsonElement(decoded).jsonObject["exp"]?.jsonPrimitive?.long ?: return false
            System.currentTimeMillis() / 1000 + skewSeconds >= exp
        }.getOrDefault(true)
    }
}
