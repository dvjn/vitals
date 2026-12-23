package dev.dvjn.vitals.ui

import java.time.ZoneOffset
import org.junit.Assert.assertEquals
import org.junit.Test

class FormatTest {
    @Test
    fun `a day reads the same from an instant or a date`() {
        assertEquals("12 Mar 2025", formatDay("2025-03-12T08:30:00Z", ZoneOffset.UTC))
        assertEquals("12 Mar 2025", formatDay("2025-03-12"))
        assertEquals("soon", formatDay("soon"))
    }

    @Test
    fun `a count takes its noun's number`() {
        assertEquals("1 record", formatCount(1, "record"))
        assertEquals("0 records", formatCount(0, "record"))
    }

    @Test
    fun `an interval reads as a phrase`() {
        assertEquals("every 15 minutes", intervalPhrase(15))
        assertEquals("every hour", intervalPhrase(60))
        assertEquals("every 6 hours", intervalPhrase(360))
    }
}
