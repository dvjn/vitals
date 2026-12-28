package dev.dvjn.vitals.auth

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ServerUrlTest {
    @Test
    fun `adds https and drops a trailing slash, query and fragment`() {
        assertEquals("https://vitals.example.com", normalizeServerUrl("vitals.example.com"))
        assertEquals("https://vitals.example.com", normalizeServerUrl("  https://vitals.example.com/ "))
        assertEquals("https://vitals.example.com/sub", normalizeServerUrl("https://vitals.example.com/sub/?x=1#y"))
    }

    @Test
    fun `keeps http and a port when given`() {
        assertEquals("http://10.0.2.2:8020", normalizeServerUrl("http://10.0.2.2:8020"))
        assertEquals("https://vitals.example.com:8443", normalizeServerUrl("vitals.example.com:8443"))
    }

    @Test
    fun `refuses what isn't a URL`() {
        assertNull(normalizeServerUrl(""))
        assertNull(normalizeServerUrl("   "))
        assertNull(normalizeServerUrl("ftp://vitals.example.com"))
        assertNull(normalizeServerUrl("https://"))
    }
}
