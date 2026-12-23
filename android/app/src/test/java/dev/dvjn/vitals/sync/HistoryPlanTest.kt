package dev.dvjn.vitals.sync

import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.ZoneOffset
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class HistoryPlanTest {
    private val utc = ZoneOffset.UTC
    private fun at(text: String) = Instant.parse(text)

    // Wednesday 16 December 2026; its week is Monday 14 to Sunday 20.
    private val week = HistoryPlan.weekOf(at("2026-12-16T10:00:00Z"), utc)

    @Test
    fun `a week runs Monday to Monday on the phone's calendar`() {
        assertEquals(Window(at("2026-12-14T00:00:00Z"), at("2026-12-21T00:00:00Z")), week)
        assertEquals(week, HistoryPlan.weekOf(at("2026-12-14T00:00:00Z"), utc))
        assertEquals(week, HistoryPlan.weekOf(at("2026-12-20T23:59:59Z"), utc))

        val kolkata = ZoneId.of("Asia/Kolkata")
        assertEquals(
            Window(at("2026-12-13T18:30:00Z"), at("2026-12-20T18:30:00Z")),
            HistoryPlan.weekOf(at("2026-12-16T10:00:00Z"), kolkata),
        )
    }

    @Test
    fun `weeks go back one at a time, with none skipped across a clock change`() {
        assertEquals(Window(at("2026-12-07T00:00:00Z"), at("2026-12-14T00:00:00Z")), HistoryPlan.previous(week, utc))

        val berlin = ZoneId.of("Europe/Berlin")
        var w = HistoryPlan.weekOf(at("2026-11-04T12:00:00Z"), berlin)
        repeat(3) {
            val before = HistoryPlan.previous(w, berlin)
            assertEquals(w.start, before.end)
            w = before
        }
        // The week of the change to winter time, 25 October, is an hour longer.
        assertEquals(Window(at("2026-10-18T22:00:00Z"), at("2026-10-25T23:00:00Z")), HistoryPlan.weekOf(at("2026-10-21T12:00:00Z"), berlin))
    }

    @Test
    fun `a type that hasn't reached a week owes all of it`() {
        val kind = KindState(pendingToken = "t", historyBefore = "2026-12-21T00:00:00Z", historyFloor = "2025-01-01T00:00:00Z")
        assertEquals(week, HistoryPlan.span(week, kind))
        // The newest week is read up to a day after now, not to its end.
        val fresh = kind.copy(historyBefore = "2026-12-16T10:00:00Z")
        assertEquals(Window(week.start, at("2026-12-17T10:00:00Z")), HistoryPlan.span(week, fresh))
    }

    @Test
    fun `a type that stopped inside a week owes the rest, from a day after where it got to`() {
        val kind = KindState(pendingToken = "t", historyBefore = "2026-12-17T06:00:00Z", historyFloor = "2025-01-01T00:00:00Z")
        assertEquals(Window(week.start, at("2026-12-18T06:00:00Z")), HistoryPlan.span(week, kind))
    }

    @Test
    fun `a type sent back to a week's start, or further, owes it nothing`() {
        val floor = "2025-01-01T00:00:00Z"
        assertNull(HistoryPlan.span(week, KindState(pendingToken = "t", historyBefore = "2026-12-14T00:00:00Z", historyFloor = floor)))
        assertNull(HistoryPlan.span(week, KindState(pendingToken = "t", historyBefore = "2026-11-02T08:00:00Z", historyFloor = floor)))
        assertNull(HistoryPlan.span(week, KindState(changesToken = "t")))
    }

    @Test
    fun `a week is read no further back than the type's floor`() {
        val kind = KindState(pendingToken = "t", historyBefore = "2026-12-21T00:00:00Z", historyFloor = "2026-12-15T12:00:00Z")
        assertEquals(Window(at("2026-12-15T12:00:00Z"), week.end), HistoryPlan.span(week, kind))
    }

    @Test
    fun `a type is exhausted by the week that holds its oldest record`() {
        val kind = KindState(pendingToken = "t", historyBefore = "2026-12-21T00:00:00Z", historyFloor = "2026-12-15T12:00:00Z")
        assertTrue(HistoryPlan.exhausts(week, kind))
        assertTrue(HistoryPlan.exhausts(week, kind.copy(historyFloor = "2026-12-14T00:00:00Z")))
        assertFalse(HistoryPlan.exhausts(week, kind.copy(historyFloor = "2026-12-13T23:59:59Z")))
    }

    @Test
    fun `a week is named by its days`() {
        val today = LocalDate.of(2026, 12, 23)
        assertEquals("Dec 14–20", HistoryPlan.label(week, utc, today))
        assertEquals("Nov 30 – Dec 6", HistoryPlan.label(HistoryPlan.weekOf(at("2026-12-02T00:00:00Z"), utc), utc, today))
        assertEquals("Dec 15–21, 2025", HistoryPlan.label(HistoryPlan.weekOf(at("2025-12-17T00:00:00Z"), utc), utc, today))
        assertEquals("Dec 28 – Jan 3", HistoryPlan.label(HistoryPlan.weekOf(at("2026-12-30T00:00:00Z"), utc), utc, LocalDate.of(2027, 1, 2)))
    }
}
