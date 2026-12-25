package com.kairso.app.data.realtime

import com.kairso.app.data.session.SessionStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import java.net.URLEncoder

/**
 * Data areas a screen can depend on. A realtime event invalidates the areas it
 * touches and every screen that loaded one of them refetches — the mobile
 * counterpart of the web's React Query invalidation (lib/realtime).
 */
object Topic {
    const val TASKS = "tasks"
    const val COMMENTS = "comments"
    const val PROJECTS = "projects"
    const val MODULES = "modules"
    const val MEETINGS = "meetings"
    const val MEMBERS = "members"
    const val WORKSPACES = "workspaces"
    const val RESOURCES = "resources"
    const val ME = "me"
    const val PERFORMANCE = "performance"
    const val ATTENDANCE = "attendance"
    const val SCHEDULES = "schedules"
    const val NOTIFICATIONS = "notifications"
    const val LABELS = "labels"
    const val FILES = "files"
    const val QUOTES = "quotes"
    const val FEEDBACK = "feedback"
    const val SETTINGS = "settings"
    const val ROLES = "roles"
    const val ORG_CHART = "org-chart"
    const val OFFICE = "office"
    const val PAYROLL = "payroll"
}

private val EVENT_TOPICS: List<Pair<String, Set<String>>> = listOf(
    "task_label." to setOf(Topic.LABELS, Topic.TASKS),
    "task.comment" to setOf(Topic.COMMENTS, Topic.TASKS),
    "task." to setOf(Topic.TASKS, Topic.PROJECTS, Topic.MODULES),
    "project.member" to setOf(Topic.MEMBERS, Topic.PROJECTS),
    "project." to setOf(Topic.PROJECTS, Topic.RESOURCES),
    "module." to setOf(Topic.MODULES, Topic.PROJECTS),
    "meeting." to setOf(Topic.MEETINGS),
    "workspace.member" to setOf(Topic.MEMBERS, Topic.WORKSPACES),
    "workspace." to setOf(Topic.WORKSPACES, Topic.RESOURCES, Topic.MEMBERS),
    "user." to setOf(Topic.ME, Topic.MEMBERS),
    "initiative." to setOf(Topic.PERFORMANCE),
    "late_log." to setOf(Topic.PERFORMANCE),
    "feedback." to setOf(Topic.PERFORMANCE),
    "attitude." to setOf(Topic.PERFORMANCE),
    "kpi_settings." to setOf(Topic.PERFORMANCE),
    "kpi_sheet." to setOf(Topic.PERFORMANCE, Topic.PAYROLL),
    "payroll." to setOf(Topic.PAYROLL),
    "attendance_correction_request." to setOf(Topic.ATTENDANCE),
    "attendance_settings." to setOf(Topic.ATTENDANCE),
    "attendance." to setOf(Topic.ATTENDANCE, Topic.PAYROLL),
    "work_schedule." to setOf(Topic.SCHEDULES, Topic.ATTENDANCE, Topic.PAYROLL),
    "work_week." to setOf(Topic.SCHEDULES),
    "notification." to setOf(Topic.NOTIFICATIONS),
    // Custom roles add permissions, so they also refresh what the user may do (ME) and member lists.
    "org.role" to setOf(Topic.ROLES, Topic.MEMBERS, Topic.ME),
    "org.chart" to setOf(Topic.ORG_CHART, Topic.PERFORMANCE),
    "office." to setOf(Topic.OFFICE),
)

fun topicsForEvent(type: String): Set<String> = EVENT_TOPICS.firstOrNull { type.startsWith(it.first) }?.second.orEmpty()

/** Keeps one WebSocket to `/ws` open while signed in and republishes invalidations. */
class Realtime(
    private val session: SessionStore,
    private val okHttp: OkHttpClient,
    private val connId: String,
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val _invalidations = MutableSharedFlow<Set<String>>(extraBufferCapacity = 64)
    val invalidations: SharedFlow<Set<String>> = _invalidations
    private val json = Json { ignoreUnknownKeys = true }

    private var socket: WebSocket? = null
    private var loop: Job? = null
    private val retryMs = listOf(1_000L, 2_000L, 5_000L, 10_000L, 30_000L)

    /** Ask every open screen depending on [topics] to reload (also used after local mutations). */
    fun invalidate(vararg topics: String) {
        _invalidations.tryEmit(topics.toSet())
    }

    fun start() {
        if (loop?.isActive == true) return
        loop = scope.launch {
            var attempt = 0
            while (true) {
                val s = session.current
                val token = s.accessToken
                if (token == null) {
                    delay(2_000); continue
                }
                val closed = kotlinx.coroutines.CompletableDeferred<Unit>()
                val host = s.serverUrl.trimEnd('/').replaceFirst("https://", "wss://").replaceFirst("http://", "ws://")
                val url = "$host/ws?token=${URLEncoder.encode(token, "UTF-8")}&connId=$connId"
                socket = okHttp.newWebSocket(Request.Builder().url(url).build(), object : WebSocketListener() {
                    override fun onOpen(webSocket: WebSocket, response: Response) {
                        attempt = 0
                        // Catch up on anything missed while disconnected.
                        _invalidations.tryEmit(setOf(Topic.NOTIFICATIONS, Topic.TASKS, Topic.COMMENTS))
                    }

                    override fun onMessage(webSocket: WebSocket, text: String) {
                        val ev = runCatching { json.parseToJsonElement(text).jsonObject }.getOrNull() ?: return
                        val type = ev["type"]?.jsonPrimitive?.content ?: return
                        val ws = ev["workspaceId"]?.jsonPrimitive?.content
                        if (ws != null && session.current.workspaceId != null && ws != session.current.workspaceId) return
                        val topics = topicsForEvent(type)
                        if (topics.isNotEmpty()) _invalidations.tryEmit(topics)
                    }

                    override fun onClosed(webSocket: WebSocket, code: Int, reason: String) { closed.complete(Unit) }
                    override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) { closed.complete(Unit) }
                })
                closed.await()
                delay(retryMs[minOf(attempt, retryMs.lastIndex)])
                attempt++
            }
        }
    }

    fun stop() {
        loop?.cancel()
        loop = null
        socket?.close(1000, null)
        socket = null
    }
}
