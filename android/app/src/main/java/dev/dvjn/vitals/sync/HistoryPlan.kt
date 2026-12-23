package dev.dvjn.vitals.sync

import java.time.DayOfWeek
import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.TemporalAdjusters

/** A span of history, from [start] up to but not [end]. */
data class Window(val start: Instant, val end: Instant)

/**
 * How history is walked: a week at a time, Monday to Sunday on the phone's
 * calendar, newest first, every record type within a week before the week
 * before it. The plan keeps nothing itself: where each type stands is in its
 * [KindState] (`historyBefore`, sent back to there; `historyFloor`, its oldest
 * record), so any week can be asked what a type still owes it.
 */
object HistoryPlan {
    /** A resumed read starts this much later than saved: records at the boundary may not all have been sent, and sending one again changes nothing. */
    val OVERLAP: Duration = Duration.ofDays(1)

    /** The week that holds [at]. */
    fun weekOf(at: Instant, zone: ZoneId): Window {
        val monday = at.atZone(zone).toLocalDate().with(TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY))
        return Window(monday.atStartOfDay(zone).toInstant(), monday.plusWeeks(1).atStartOfDay(zone).toInstant())
    }

    /** The week before [week]. */
    fun previous(week: Window, zone: ZoneId): Window = weekOf(week.start.minusSeconds(1), zone)

    /**
     * What a type still has to send of [week]: nothing (null) once it has
     * been sent back to the week's start; else from the week's start, or the
     * type's floor if that's later, up to the week's end, or to a day after
     * where it had got to if it stopped inside the week.
     */
    fun span(week: Window, kind: KindState): Window? {
        val before = kind.historyBefore?.let(Instant::parse) ?: return null
        if (!before.isAfter(week.start)) return null
        val floor = kind.historyFloor?.let(Instant::parse)
        val start = if (floor != null && floor.isAfter(week.start)) floor else week.start
        val end = minOf(week.end, before.plus(OVERLAP))
        return if (start.isBefore(end)) Window(start, end) else null
    }

    /** Whether [week] reaches back to the type's oldest record, so the type has no history left after it. */
    fun exhausts(week: Window, kind: KindState): Boolean {
        val floor = kind.historyFloor?.let(Instant::parse) ?: return true
        return !week.start.isAfter(floor)
    }

    private val monthDay = DateTimeFormatter.ofPattern("MMM d")

    /** The week as its days: `Dec 9–15`, `Nov 30 – Dec 6`, with the year when it isn't [today]'s. */
    fun label(week: Window, zone: ZoneId, today: LocalDate = LocalDate.now(zone)): String {
        val first = week.start.atZone(zone).toLocalDate()
        val last = week.end.atZone(zone).toLocalDate().minusDays(1)
        val days = if (first.month == last.month) "${monthDay.format(first)}–${last.dayOfMonth}" else "${monthDay.format(first)} – ${monthDay.format(last)}"
        return if (last.year == today.year) days else "$days, ${last.year}"
    }
}
