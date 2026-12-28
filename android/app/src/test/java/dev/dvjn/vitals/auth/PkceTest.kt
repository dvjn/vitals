package dev.dvjn.vitals.auth

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class PkceTest {
    @Test
    fun `challenge is the S256 of the verifier, as in RFC 7636 appendix B`() {
        assertEquals(
            "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
            Pkce.challengeOf("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"),
        )
    }

    @Test
    fun `a generated verifier is 43 unreserved characters and differs each time`() {
        val a = Pkce.generate()
        val b = Pkce.generate()
        assertEquals(43, a.verifier.length)
        assertTrue(a.verifier.matches(Regex("^[A-Za-z0-9_-]+$")))
        assertNotEquals(a.verifier, b.verifier)
        assertEquals(Pkce.challengeOf(a.verifier), a.challenge)
    }
}
