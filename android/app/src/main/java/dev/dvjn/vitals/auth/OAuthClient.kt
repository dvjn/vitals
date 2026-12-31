package dev.dvjn.vitals.auth

import dev.dvjn.vitals.api.json
import java.io.IOException
import java.time.Instant
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.FormBody
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response

const val REDIRECT_URI = "dev.dvjn.vitals:/oauth"
const val SCOPES = "health:read health:write"
const val CLIENT_NAME = "Vitals for Android"

/** The server's OAuth metadata (RFC 8414), the fields the app uses. */
@Serializable
data class ServerMetadata(
    val issuer: String,
    @SerialName("authorization_endpoint") val authorizationEndpoint: String,
    @SerialName("token_endpoint") val tokenEndpoint: String,
    @SerialName("registration_endpoint") val registrationEndpoint: String? = null,
    @SerialName("revocation_endpoint") val revocationEndpoint: String? = null,
    @SerialName("code_challenge_methods_supported") val codeChallengeMethods: List<String> = emptyList(),
)

@Serializable
data class TokenResponse(
    @SerialName("access_token") val accessToken: String,
    @SerialName("refresh_token") val refreshToken: String? = null,
    @SerialName("expires_in") val expiresIn: Long = 3600,
)

/** An OAuth error response, or a request that failed some other way. */
class OAuthException(val error: String, message: String) : IOException(message)

/** The OAuth requests the app makes of a vitals server: a public client with PKCE. */
class OAuthClient(http: OkHttpClient) {
    // Bounds a whole request, as one for tokens can't be cancelled and holds up the others.
    private val http = http.newBuilder().callTimeout(30, TimeUnit.SECONDS).build()

    suspend fun discover(serverUrl: String): ServerMetadata {
        val url = "$serverUrl/.well-known/oauth-authorization-server"
        val meta = call(Request.Builder().url(url).build()) { json.decodeFromString(ServerMetadata.serializer(), it) }
        if (meta.issuer.trimEnd('/') != serverUrl) {
            throw OAuthException("invalid_issuer", "The server calls itself ${meta.issuer}. Enter that address instead.")
        }
        if ("S256" !in meta.codeChallengeMethods) {
            throw OAuthException("unsupported_server", "The server doesn't take PKCE with S256.")
        }
        if (meta.registrationEndpoint == null) {
            throw OAuthException("unsupported_server", "The server doesn't let apps register.")
        }
        return meta
    }

    /** Registers the app as a public client (RFC 7591) and returns its client ID. */
    suspend fun register(meta: ServerMetadata): String {
        val body = """
            {"client_name":"$CLIENT_NAME","redirect_uris":["$REDIRECT_URI"],
             "token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"],
             "response_types":["code"]}
        """.trimIndent().toRequestBody("application/json".toMediaType())
        val request = Request.Builder().url(meta.registrationEndpoint!!).post(body).build()
        return call(request) { json.parseToJsonElement(it).jsonObject["client_id"]!!.jsonPrimitive.content }
    }

    fun authorizationUrl(meta: ServerMetadata, clientId: String, pkce: Pkce, state: String): String =
        meta.authorizationEndpoint.toHttpUrl().newBuilder()
            .addQueryParameter("response_type", "code")
            .addQueryParameter("client_id", clientId)
            .addQueryParameter("redirect_uri", REDIRECT_URI)
            .addQueryParameter("scope", SCOPES)
            .addQueryParameter("state", state)
            .addQueryParameter("code_challenge", pkce.challenge)
            .addQueryParameter("code_challenge_method", "S256")
            .build().toString()

    suspend fun exchangeCode(tokenEndpoint: String, clientId: String, code: String, verifier: String): TokenResponse =
        token(
            tokenEndpoint,
            FormBody.Builder()
                .add("grant_type", "authorization_code")
                .add("code", code)
                .add("redirect_uri", REDIRECT_URI)
                .add("client_id", clientId)
                .add("code_verifier", verifier)
                .build(),
        )

    suspend fun refresh(tokenEndpoint: String, clientId: String, refreshToken: String): TokenResponse =
        token(
            tokenEndpoint,
            FormBody.Builder()
                .add("grant_type", "refresh_token")
                .add("refresh_token", refreshToken)
                .add("client_id", clientId)
                .build(),
        )

    /** Revokes a token and those issued with it (RFC 7009). */
    suspend fun revoke(revocationEndpoint: String, clientId: String, token: String) {
        val body = FormBody.Builder()
            .add("token", token)
            .add("token_type_hint", "refresh_token")
            .add("client_id", clientId)
            .build()
        call(Request.Builder().url(revocationEndpoint).post(body).build()) { }
    }

    private suspend fun token(endpoint: String, form: FormBody): TokenResponse =
        call(Request.Builder().url(endpoint).post(form).build()) { json.decodeFromString(TokenResponse.serializer(), it) }

    private suspend fun <T> call(request: Request, parse: (String) -> T): T = withContext(Dispatchers.IO) {
        http.newCall(request).execute().use { response ->
            val body = response.body.string()
            if (!response.isSuccessful) throw errorOf(response, body)
            try {
                parse(body)
            } catch (e: Exception) {
                throw OAuthException("invalid_response", "The server's answer couldn't be read.")
            }
        }
    }

    private fun errorOf(response: Response, body: String): OAuthException {
        val obj = runCatching { json.parseToJsonElement(body).jsonObject }.getOrNull()
        val error = obj?.get("error")?.jsonPrimitive?.content ?: "http_${response.code}"
        val description = obj?.get("error_description")?.jsonPrimitive?.content
            ?: obj?.get("message")?.jsonPrimitive?.content
            ?: "The server answered ${response.code}."
        return OAuthException(error, description)
    }
}

fun TokenResponse.expiresAt(now: Instant = Instant.now()): Instant = now.plusSeconds(expiresIn)
