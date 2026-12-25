package com.kairso.app.feature.meetings

import com.kairso.app.data.api.generated.MeetingItem
import org.junit.Assert.assertEquals
import org.junit.Test

class MeetingDraftTest {
    private fun row(id: String, content: String, note: String? = null, module: String? = null) = MeetingItem(id = id, content = content, note = note, module = module)
    private fun draft(vararg rows: MeetingItem) = MeetingDraft(title = "T", date = "2026-12-25", items = rows.toList())

    @Test
    fun keepsTypedTextAndTakesOthersChanges() {
        val base = draft().savable(null)
        val merged = mergeServer(draft().copy(summary = "typing "), base, draft().copy(location = "HN"))
        assertEquals("typing ", merged.summary)
        assertEquals("HN", merged.location)
    }

    @Test
    fun mergesRowsByIdAndField() {
        val base = draft(row("1", "a"), row("2", "b"), row("3", "c"), row("4", "d")).savable(null)
        val local = draft(row("1", "a2"), row("2", "b"), row("3", "c"), row("9", "new"), row("8", "", module = "M"))
        val server = draft(row("1", "a", note = "n"), row("3", "c"), row("4", "d"), row("5", "e"))
        val merged = mergeServer(local, base, server)
        assertEquals(listOf("1", "3", "5", "9", "8"), merged.items.map { it.id })
        assertEquals("a2", merged.items[0].content)
        assertEquals("n", merged.items[0].note)
    }

    @Test
    fun incompleteRowsNeverEraseWhatIsSaved() {
        val base = draft(row("1", "a")).savable(null)
        val body = draft(row("1", "", module = "x"), row("2", "", module = "y")).copy(title = " ").savable(base)
        assertEquals("T", body.title)
        assertEquals(listOf("a"), body.items.map { it.content })
    }
}
