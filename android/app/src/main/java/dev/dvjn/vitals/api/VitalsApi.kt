package dev.dvjn.vitals.api

import dev.dvjn.vitals.auth.Auth
import dev.dvjn.vitals.auth.SignedOutException
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody

/** A request the server refused, with its message. */
class ApiException(val code: Int, message: String) : IOException(message)

/** The server's API, called with the session's access token. */
class VitalsApi(private val http: OkHttpClient, private val auth: Auth) {

    /** Sends one batch of Health Connect records and deletions. */
    suspend fun sendRecords(body: ByteArray): BatchResult =
        send("/api/health-connect/records", body.toRequestBody(JSON)) {
            json.decodeFromString(BatchResult.serializer(), it)
        }

    /** Sends a crash or diagnostic report (debug builds). */
    suspend fun sendReport(body: String) {
        send("/api/diagnostics", body.toRequestBody(JSON)) { }
    }

    suspend fun connections(): List<Connection> =
        send("/api/connections", null) { json.decodeFromString(ConnectionList.serializer(), it).connections }

    /** Queues a sync of a connection at the server; returns its message. */
    suspend fun syncConnection(provider: String): String? =
        send("/api/connections/$provider/sync", "".toRequestBody(JSON)) {
            json.decodeFromString(ApiMessage.serializer(), it).message
        }

    private suspend fun <T> send(path: String, body: RequestBody?, parse: (String) -> T): T {
        val server = auth.serverUrl ?: throw SignedOutException()
        var token = auth.accessToken()
        repeat(2) { attempt ->
            val request = Request.Builder()
                .url(server + path)
                .header("Authorization", "Bearer $token")
                .header("Accept", "application/json")
                .apply { if (body != null) post(body) }
                .build()
            val (code, text) = withContext(Dispatchers.IO) {
                http.newCall(request).execute().use { it.code to it.body.string() }
            }
            if (code == 401 && attempt == 0) {
                token = auth.accessToken(stale = token)
                return@repeat
            }
            if (code !in 200..299) {
                val message = runCatching { json.decodeFromString(ApiMessage.serializer(), text).message }.getOrNull()
                throw ApiException(code, message ?: "The server answered $code.")
            }
            return parse(text)
        }
        throw ApiException(401, "The server refused the session. Sign in again.")
    }

    private companion object {
        val JSON = "application/json".toMediaType()
    }
}
