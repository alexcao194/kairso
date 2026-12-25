package com.kairso.app.feature.meetings

import android.content.Context
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.kairso.app.AppContainer
import com.kairso.app.data.api.ApiException
import com.kairso.app.data.api.generated.CreateMeetingMinutesRequest
import com.kairso.app.data.api.generated.MeetingItem
import com.kairso.app.data.api.generated.MeetingItemStatus
import com.kairso.app.data.api.generated.MeetingMinutesResponse
import com.kairso.app.data.api.generated.MeetingParticipant
import com.kairso.app.data.api.generated.MeetingSection
import com.kairso.app.data.api.generated.ParticipantKind
import com.kairso.app.data.api.generated.UpdateMeetingMinutesRequest
import com.kairso.app.data.realtime.Topic
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.Serializable
import java.time.LocalDate
import java.time.OffsetDateTime
import java.util.UUID

/** Meeting minutes as they are being typed. */
@Serializable
data class MeetingDraft(
    val title: String = "",
    val date: String = LocalDate.now().toString(),
    val location: String = "",
    val summary: String = "",
    val projectId: String? = null,
    val attendees: List<MeetingParticipant> = emptyList(),
    val recorders: List<MeetingParticipant> = emptyList(),
    val items: List<MeetingItem> = emptyList(),
) {
    val isEmpty get() = title.isBlank() && location.isBlank() && summary.isBlank() && attendees.isEmpty() && recorders.isEmpty() && items.all { it.isBlankRow }
    /** Something typed that [savable] has to leave out. */
    val hasUnsavable get() = title.isBlank() || items.any { !it.isBlankRow && it.content.isNullOrBlank() }

    /**
     * What can be saved right now, trimmed the way the server does so the two compare equal. The server
     * refuses an empty title and rows without content; while those are being typed, the last synced
     * version stands in (a new row is left out) and the rest still gets saved.
     */
    fun savable(synced: MeetingDraft?): MeetingDraft {
        val before = synced?.items.orEmpty().associateBy { it.id }
        return copy(
            title = title.trim().ifEmpty { synced?.title.orEmpty() },
            location = location.trim(), summary = summary.trim(),
            attendees = people(attendees), recorders = people(recorders),
            items = items.mapNotNull {
                when {
                    it.isBlankRow -> null
                    it.content.isNullOrBlank() -> before[it.id]
                    else -> it.normalized()
                }
            },
        )
    }

    companion object {
        fun from(m: MeetingMinutesResponse) = MeetingDraft(
            title = m.title.orEmpty(), date = m.meetingDate.orEmpty().take(10).ifEmpty { LocalDate.now().toString() },
            location = m.location.orEmpty(), summary = m.summary.orEmpty(), projectId = m.projectId?.ifEmpty { null },
            attendees = m.attendees.orEmpty(), recorders = m.recorders.orEmpty(), items = m.items.orEmpty(),
        )
    }
}

fun newMeetingItem(section: MeetingSection) = MeetingItem(id = UUID.randomUUID().toString(), section = section, status = MeetingItemStatus.Open)

val MeetingItem.isBlankRow get() = content.isNullOrBlank() && module.isNullOrBlank() && note.isNullOrBlank() && tasks.isNullOrEmpty()

private fun MeetingItem.normalized() = MeetingItem(
    content = content.orEmpty().trim(), id = id, module = module.orEmpty().trim(), note = note.orEmpty().trim(), priority = priority == true,
    section = section ?: MeetingSection.Planned, status = if (status == MeetingItemStatus.Done) status else MeetingItemStatus.Open, tasks = tasks.orEmpty(),
)

private fun people(ps: List<MeetingParticipant>) = ps.filter { !it.name.isNullOrBlank() }.map {
    if (it.userId.isNullOrEmpty()) MeetingParticipant(ParticipantKind.Group, it.name!!.trim()) else MeetingParticipant(ParticipantKind.User, it.name!!.trim(), it.userId)
}

/** Only the changed fields, so saving one never rewrites what a colleague changed in another. Null when nothing changed. */
private fun patch(body: MeetingDraft, synced: MeetingDraft): UpdateMeetingMinutesRequest? {
    fun <T> changed(get: (MeetingDraft) -> T): T? = get(body).takeIf { it != get(synced) }
    return UpdateMeetingMinutesRequest(
        attendees = changed { it.attendees }, items = changed { it.items }, location = changed { it.location }, meetingDate = changed { it.date },
        projectId = changed { it.projectId.orEmpty() },
        recorders = changed { it.recorders }, summary = changed { it.summary }, title = changed { it.title },
    ).takeIf { it != UpdateMeetingMinutesRequest() }
}

/** Three-way merge from [base]: untouched parts follow the server, edited parts stay exactly as typed. */
internal fun mergeServer(draft: MeetingDraft, base: MeetingDraft, server: MeetingDraft): MeetingDraft {
    val mine = draft.savable(base)
    val theirs = server.savable(null)
    fun <T> take(get: (MeetingDraft) -> T): T = if (get(mine) == get(base) && get(theirs) != get(mine)) get(theirs) else get(draft)
    return MeetingDraft(
        title = take { it.title }, date = take { it.date }, location = take { it.location }, summary = take { it.summary },
        projectId = take { it.projectId }, attendees = take { it.attendees }, recorders = take { it.recorders },
        items = mergeItems(draft.items, base.items, theirs.items),
    )
}

private fun mergeItems(local: List<MeetingItem>, base: List<MeetingItem>, server: List<MeetingItem>): List<MeetingItem> {
    val inBase = base.associateBy { it.id }
    val inServer = server.associateBy { it.id }
    val merged = LinkedHashMap<String?, MeetingItem>()
    for (l in local) {
        val b = inBase[l.id]
        val s = inServer[l.id]
        val n = l.normalized()
        when {
            // Gone on the server: drop it unless it is new here or was edited since.
            s == null -> if (b == null || n != b) merged[l.id] = l
            b == null -> merged[l.id] = l
            else -> {
                fun <T> pick(get: (MeetingItem) -> T): T = if (get(n) == get(b) && get(s) != get(n)) get(s) else get(l)
                merged[l.id] = l.copy(
                    content = pick { it.content }, module = pick { it.module }, note = pick { it.note }, priority = pick { it.priority },
                    section = pick { it.section }, status = pick { it.status }, tasks = pick { it.tasks },
                )
            }
        }
    }
    server.forEach { if (it.id !in merged && it.id !in inBase) merged[it.id] = it }
    return server.mapNotNull { merged[it.id] } + merged.values.filter { it.id !in inServer }
}

enum class SaveState { Saved, Pending, Saving, Failed }

/**
 * Minutes that save themselves. Every change is kept on this device at once and sent to the server after
 * a short pause; leaving the screen sends what is left. New minutes are created as soon as they have a
 * title. Signed minutes are only saved on request: a signature must not end up under text that changed by itself.
 */
class MeetingEditing(private val app: AppContainer, context: Context, private val wsId: String, private val userId: String, id: String?) {
    @Serializable
    private data class Stored(val draft: MeetingDraft, val base: MeetingDraft? = null)

    private val prefs = context.applicationContext.getSharedPreferences("kairso_meeting_drafts", Context.MODE_PRIVATE)
    private val newKey = "$userId.new.$wsId"
    private val key get() = meetingId?.let { "$userId.$it" } ?: newKey

    var meetingId by mutableStateOf(id)
        private set
    var meeting by mutableStateOf<MeetingMinutesResponse?>(null)
        private set
    var draft by mutableStateOf(MeetingDraft())
        private set
    var loaded by mutableStateOf(id == null)
        private set
    var restored by mutableStateOf(false)
        private set
    private var base by mutableStateOf<MeetingDraft?>(null)
    private var saving by mutableStateOf(false)
    var error by mutableStateOf<Throwable?>(null)
        private set
    private var timer: Job? = null
    private var waitingSince = 0L
    private var open = true
    private val lock = Mutex()

    val signed get() = !meeting?.signatures.isNullOrEmpty()
    val pending get() = base?.let { patch(draft.savable(it), it) != null } ?: !draft.isEmpty
    val state get() = when {
        saving -> SaveState.Saving
        !pending -> SaveState.Saved
        error != null -> SaveState.Failed
        else -> SaveState.Pending
    }
    /** The typed text is only on this device. */
    val localOnly get() = state == SaveState.Failed || (pending && (signed || meetingId == null))

    init {
        if (id == null && newKey !in creating) stored()?.let { draft = it.draft; restored = true }
    }

    private fun stored(): Stored? = prefs.getString(key, null)?.let { runCatching { app.json.decodeFromString<Stored>(it) }.getOrNull() }

    /** Keep on this device whatever the server doesn't have yet. */
    private fun persist() {
        val keep = if (meetingId == null) !draft.isEmpty else pending || draft.hasUnsavable
        prefs.edit().apply { if (keep) putString(key, app.json.encodeToString(Stored.serializer(), Stored(draft, base))) else remove(key) }.apply()
    }

    fun edit(change: (MeetingDraft) -> MeetingDraft) {
        draft = change(draft)
        persist()
        if (signed) return
        val now = System.currentTimeMillis()
        if (waitingSince == 0L) waitingSince = now
        // At least every few seconds, even while someone types without pausing.
        later((waitingSince + MAX_WAIT_MS - now).coerceIn(0, QUIET_MS))
    }

    fun editItem(id: String?, change: (MeetingItem) -> MeetingItem) = edit { d -> d.copy(items = d.items.map { if (it.id == id) change(it) else it }) }

    private fun later(ms: Long) {
        timer?.cancel()
        timer = scope.launch { delay(ms); scope.launch { save() } }
    }

    /** Take in a server copy; [sent] is what we had just written when it is the answer to our own save. */
    fun receive(m: MeetingMinutesResponse, sent: MeetingDraft? = null) {
        val seen = parseTime(meeting?.updatedAt)
        val at = parseTime(m.updatedAt)
        if (seen != null && at != null && at < seen) return
        val server = MeetingDraft.from(m)
        val from = sent ?: base
        meeting = m
        if (from != null) draft = mergeServer(draft, from, server)
        else {
            val kept = stored()
            draft = if (kept?.base != null) mergeServer(kept.draft, kept.base, server) else server
            restored = kept != null
        }
        base = server.savable(null)
        loaded = true
        persist()
        if (from == null && pending && !signed) later(0)
    }

    suspend fun save(): Boolean {
        timer?.cancel()
        waitingSince = 0
        return lock.withLock {
            try {
                while (true) {
                    val body = draft.savable(base)
                    val id = meetingId
                    if (id == null) {
                        if (body.title.isEmpty()) break
                        saving = true
                        creating += newKey
                        try {
                            val m = app.api.createMeeting(
                                wsId,
                                CreateMeetingMinutesRequest(
                                    attendees = body.attendees, items = body.items, location = body.location, meetingDate = body.date,
                                    projectId = body.projectId, recorders = body.recorders, summary = body.summary, title = body.title,
                                ),
                            )
                            prefs.edit().remove(newKey).apply()
                            meetingId = m.id
                            receive(m, body)
                        } finally {
                            creating -= newKey
                        }
                    } else {
                        val synced = base ?: break
                        val changes = patch(body, synced) ?: break
                        saving = true
                        receive(app.api.updateMeeting(id, changes), body)
                    }
                    if (!open) app.realtime.invalidate(Topic.MEETINGS)
                }
                error = null
                true
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Throwable) {
                error = e
                persist()
                val rejected = e is ApiException && e.status in 400..499
                // A failed creation is not repeated by itself: it may have gone through before the connection dropped.
                if (open && !rejected && meetingId != null) later(RETRY_MS)
                false
            } finally {
                saving = false
            }
        }
    }

    /** Send what is left without waiting for the pause (the app goes to the background). */
    fun flush() { if (!signed && pending) scope.launch { save() } }

    fun close() {
        open = false
        timer?.cancel()
        flush()
        if (meetingId != null) app.realtime.invalidate(Topic.MEETINGS)
    }

    /** Drop what the server doesn't have. */
    fun discard() {
        timer?.cancel()
        prefs.edit().remove(key).apply()
        draft = meeting?.let { MeetingDraft.from(it) } ?: MeetingDraft()
        error = null
        restored = false
    }

    /** The minutes were deleted: nothing left to save. */
    fun forget() {
        discard()
        open = false
    }

    private fun parseTime(s: String?) = s?.let { runCatching { OffsetDateTime.parse(it).toInstant() }.getOrNull() }

    private companion object {
        const val QUIET_MS = 1000L
        const val MAX_WAIT_MS = 5000L
        const val RETRY_MS = 8000L
        /** Outlives the screen, so leaving it doesn't cut a save short. */
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
        /** New-minutes drafts being created right now (the screen may already be closed). */
        val creating = mutableSetOf<String>()
    }
}
