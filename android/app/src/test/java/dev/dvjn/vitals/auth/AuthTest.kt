package dev.dvjn.vitals.auth

import android.content.SharedPreferences
import java.io.File
import java.nio.file.Files
import java.time.Instant
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.test.runTest
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.OkHttpClient
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Test

class AuthTest {
    private val server = MockWebServer()
    private val store = MemoryStore()
    private var now = Instant.parse("2026-03-01T08:00:00Z")

    @Before
    fun start() = server.start()

    @After
    fun stop() = server.close()

    private fun session(expiresAt: Instant) = Session(
        serverUrl = server.url("/").toString().trimEnd('/'),
        tokenEndpoint = server.url("/oauth/token").toString(),
        revocationEndpoint = server.url("/oauth/revoke").toString(),
        clientId = "abc",
        accessToken = "at1",
        refreshToken = "rt1",
        expiresAtEpochSecond = expiresAt.epochSecond,
    )

    private fun auth() = Auth(OAuthClient(OkHttpClient()), store, MemoryPrefs(), now = { now })

    private fun tokens(at: String, rt: String) = MockResponse.Builder().code(200)
        .addHeader("Content-Type", "application/json")
        .body("""{"access_token":"$at","refresh_token":"$rt","expires_in":3600}""").build()

    @Test
    fun `a fresh access token is used as it is`() = runTest {
        store.save(session(now.plusSeconds(600)))
        assertEquals("at1", auth().accessToken())
        assertEquals(0, server.requestCount)
    }

    @Test
    fun `an expiring token is refreshed and the turned-over refresh token kept`() = runTest {
        store.save(session(now.plusSeconds(30)))
        server.enqueue(tokens("at2", "rt2"))
        val auth = auth()
        assertEquals("at2", auth.accessToken())
        assertEquals("rt2", store.load()!!.refreshToken)
        assertTrue(server.takeRequest().body!!.utf8().contains("refresh_token=rt1"))
    }

    @Test
    fun `a token the server refused is refreshed even before it expires`() = runTest {
        store.save(session(now.plusSeconds(600)))
        server.enqueue(tokens("at2", "rt2"))
        assertEquals("at2", auth().accessToken(stale = "at1"))
    }

    @Test
    fun `callers at once share one refresh`() = runTest {
        store.save(session(now.minusSeconds(1)))
        server.enqueue(tokens("at2", "rt2"))
        val auth = auth()
        val got = (1..5).map { async { auth.accessToken() } }.awaitAll()
        assertEquals(List(5) { "at2" }, got)
        assertEquals(1, server.requestCount)
    }

    @Test
    fun `a refresh whose caller is cancelled still keeps the new tokens`() = runTest {
        store.save(session(now.minusSeconds(1)))
        server.enqueue(tokens("at2", "rt2").newBuilder().headersDelay(300, TimeUnit.MILLISECONDS).build())
        val auth = auth()
        val caller = async(Dispatchers.Default) { auth.accessToken() }
        server.takeRequest()
        val waiting = async(Dispatchers.Default) { auth.accessToken(stale = "at2") }
        caller.cancel()
        waiting.cancelAndJoin()
        caller.join()

        assertTrue(caller.isCancelled)
        assertEquals("rt2", store.load()!!.refreshToken)
        assertEquals("at2", auth.accessToken())
        assertEquals(1, server.requestCount)
    }

    @Test
    fun `a refused refresh token signs out`() = runTest {
        store.save(session(now.minusSeconds(1)))
        server.enqueue(
            MockResponse.Builder().code(400).addHeader("Content-Type", "application/json")
                .body("""{"error":"invalid_grant"}""").build(),
        )
        val auth = auth()
        try {
            auth.accessToken()
            fail("expected to be signed out")
        } catch (_: SignedOutException) {
        }
        assertNull(store.load())
        assertTrue(auth.state.value is AuthState.SignedOut)
    }

    @Test
    fun `signing out revokes the refresh token and forgets the session`() = runTest {
        store.save(session(now.plusSeconds(600)))
        server.enqueue(MockResponse.Builder().code(200).build())
        val auth = auth()
        auth.signOut()
        val request = server.takeRequest()
        assertEquals("/oauth/revoke", request.url.encodedPath)
        assertTrue(request.body!!.utf8().contains("token=rt1"))
        assertNull(store.load())
        assertTrue(auth.state.value is AuthState.SignedOut)
    }

    @Test
    fun `the session file is sealed and a file that won't open is dropped`() {
        val dir = Files.createTempDirectory("session").toFile()
        val file = File(dir, "session.sealed")
        val sealer = object : Sealer {
            override fun seal(plain: ByteArray) = plain.map { (it.toInt() xor 0x5a).toByte() }.toByteArray()
            override fun open(sealed: ByteArray) = seal(sealed)
        }
        val fileStore = FileSessionStore(file, sealer)
        val s = session(now)
        fileStore.save(s)
        assertTrue("rt1" !in file.readText())
        assertEquals(s, fileStore.load())

        file.writeText("not sealed")
        assertNull(fileStore.load())
        assertTrue(!file.exists())
        dir.deleteRecursively()
    }
}

private class MemoryStore : SessionStore {
    private var s: Session? = null
    override fun load() = s
    override fun save(session: Session) {
        s = session
    }
    override fun clear() {
        s = null
    }
}

private class MemoryPrefs : SharedPreferences {
    private val map = mutableMapOf<String, Any?>()
    override fun getAll(): MutableMap<String, *> = map
    override fun getString(key: String, defValue: String?) = map[key] as String? ?: defValue
    override fun getStringSet(key: String, defValues: MutableSet<String>?) = defValues
    override fun getInt(key: String, defValue: Int) = map[key] as Int? ?: defValue
    override fun getLong(key: String, defValue: Long) = map[key] as Long? ?: defValue
    override fun getFloat(key: String, defValue: Float) = map[key] as Float? ?: defValue
    override fun getBoolean(key: String, defValue: Boolean) = map[key] as Boolean? ?: defValue
    override fun contains(key: String) = key in map
    override fun registerOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener?) = Unit
    override fun unregisterOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener?) = Unit
    override fun edit(): SharedPreferences.Editor = object : SharedPreferences.Editor {
        override fun putString(key: String, value: String?) = apply { map[key] = value }
        override fun putStringSet(key: String, values: MutableSet<String>?) = apply { map[key] = values }
        override fun putInt(key: String, value: Int) = apply { map[key] = value }
        override fun putLong(key: String, value: Long) = apply { map[key] = value }
        override fun putFloat(key: String, value: Float) = apply { map[key] = value }
        override fun putBoolean(key: String, value: Boolean) = apply { map[key] = value }
        override fun remove(key: String) = apply { map.remove(key) }
        override fun clear() = apply { map.clear() }
        override fun commit() = true
        override fun apply() = Unit
    }
}
