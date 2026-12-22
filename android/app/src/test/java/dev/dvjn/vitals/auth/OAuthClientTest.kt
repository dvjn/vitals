package dev.dvjn.vitals.auth

import kotlinx.coroutines.test.runTest
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Test

class OAuthClientTest {
    private val server = MockWebServer()
    private val client = OAuthClient(OkHttpClient())
    private lateinit var base: String

    @Before
    fun start() {
        server.start()
        base = server.url("/").toString().trimEnd('/')
    }

    @After
    fun stop() = server.close()

    private fun metadata(issuer: String = base) = """
        {"issuer":"$issuer","authorization_endpoint":"$base/oauth/authorize","token_endpoint":"$base/oauth/token",
         "registration_endpoint":"$base/oauth/register","revocation_endpoint":"$base/oauth/revoke",
         "code_challenge_methods_supported":["S256"],"scopes_supported":["health:read","health:write"]}
    """.trimIndent()

    private fun json(code: Int, body: String) =
        MockResponse.Builder().code(code).addHeader("Content-Type", "application/json").body(body).build()

    @Test
    fun `discovers the server's metadata`() = runTest {
        server.enqueue(json(200, metadata()))
        val meta = client.discover(base)
        assertEquals("$base/oauth/token", meta.tokenEndpoint)
        assertEquals("/.well-known/oauth-authorization-server", server.takeRequest().url.encodedPath)
    }

    @Test
    fun `refuses a server that names another issuer`() = runTest {
        server.enqueue(json(200, metadata(issuer = "https://elsewhere.example")))
        try {
            client.discover(base)
            fail("expected an error")
        } catch (e: OAuthException) {
            assertEquals("invalid_issuer", e.error)
        }
    }

    @Test
    fun `registers as a public client with the app's redirect URI`() = runTest {
        server.enqueue(json(200, metadata()))
        server.enqueue(json(201, """{"client_id":"abc","token_endpoint_auth_method":"none"}"""))
        val id = client.register(client.discover(base))
        assertEquals("abc", id)
        server.takeRequest()
        val body = server.takeRequest().body!!.utf8()
        assertTrue(body.contains("\"redirect_uris\":[\"dev.dvjn.vitals:/oauth\"]"))
        assertTrue(body.contains("\"token_endpoint_auth_method\":\"none\""))
    }

    @Test
    fun `builds the authorization URL with PKCE and both scopes`() = runTest {
        server.enqueue(json(200, metadata()))
        val pkce = Pkce("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk")
        val url = client.authorizationUrl(client.discover(base), "abc", pkce, "st").toHttpUrl()
        assertEquals("code", url.queryParameter("response_type"))
        assertEquals("abc", url.queryParameter("client_id"))
        assertEquals("dev.dvjn.vitals:/oauth", url.queryParameter("redirect_uri"))
        assertEquals("health:read health:write", url.queryParameter("scope"))
        assertEquals("st", url.queryParameter("state"))
        assertEquals("E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", url.queryParameter("code_challenge"))
        assertEquals("S256", url.queryParameter("code_challenge_method"))
    }

    @Test
    fun `trades a code with its verifier`() = runTest {
        server.enqueue(json(200, """{"access_token":"at","refresh_token":"rt","expires_in":3600,"token_type":"Bearer"}"""))
        val tokens = client.exchangeCode("$base/oauth/token", "abc", "the-code", "the-verifier")
        assertEquals("at", tokens.accessToken)
        assertEquals("rt", tokens.refreshToken)
        val form = server.takeRequest().body!!.utf8()
        assertTrue(form.contains("grant_type=authorization_code"))
        assertTrue(form.contains("code=the-code"))
        assertTrue(form.contains("code_verifier=the-verifier"))
        assertTrue(form.contains("client_id=abc"))
    }

    @Test
    fun `reads an OAuth error`() = runTest {
        server.enqueue(json(400, """{"error":"invalid_grant","error_description":"The refresh token is no longer valid."}"""))
        try {
            client.refresh("$base/oauth/token", "abc", "old")
            fail("expected an error")
        } catch (e: OAuthException) {
            assertEquals("invalid_grant", e.error)
            assertEquals("The refresh token is no longer valid.", e.message)
        }
    }

    @Test
    fun `revokes a refresh token`() = runTest {
        server.enqueue(MockResponse.Builder().code(200).build())
        client.revoke("$base/oauth/revoke", "abc", "rt")
        val form = server.takeRequest().body!!.utf8()
        assertTrue(form.contains("token=rt"))
        assertTrue(form.contains("token_type_hint=refresh_token"))
    }
}
