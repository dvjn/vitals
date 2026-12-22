package dev.dvjn.vitals.auth

import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64

/** A PKCE pair (RFC 7636): the verifier the app keeps and its S256 challenge. */
class Pkce(val verifier: String) {
    val challenge: String = challengeOf(verifier)

    companion object {
        fun generate(random: SecureRandom = SecureRandom()): Pkce = Pkce(randomToken(32, random))

        fun challengeOf(verifier: String): String =
            base64Url(MessageDigest.getInstance("SHA-256").digest(verifier.toByteArray(Charsets.US_ASCII)))
    }
}

/** A URL-safe random string of [bytes] random bytes, for `state` and verifiers. */
fun randomToken(bytes: Int = 32, random: SecureRandom = SecureRandom()): String =
    base64Url(ByteArray(bytes).also(random::nextBytes))

private fun base64Url(bytes: ByteArray): String = Base64.getUrlEncoder().withoutPadding().encodeToString(bytes)
