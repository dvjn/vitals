package dev.dvjn.vitals.auth

import android.content.SharedPreferences
import android.net.Uri
import androidx.core.content.edit
import java.time.Instant
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

sealed interface AuthState {
    data class SignedOut(val message: String? = null) : AuthState
    data class SignedIn(val serverUrl: String) : AuthState
}

/** The session asked the server for a token it no longer gives: sign in again. */
class SignedOutException : Exception("Signed out. Sign in again.")

/**
 * Signing in to a server and keeping its tokens fresh. One refresh runs at a
 * time, since the server turns a refresh token over on each use and takes a
 * replaced one for stolen once its successor has been used. A request for
 * tokens, once begun, finishes and its tokens are saved even when the caller
 * is cancelled.
 */
class Auth(
    private val oauth: OAuthClient,
    private val store: SessionStore,
    private val pending: SharedPreferences,
    private val now: () -> Instant = Instant::now,
) {
    private val mutex = Mutex()
    private var session: Session? = store.load()
    private val _state = MutableStateFlow<AuthState>(session?.let { AuthState.SignedIn(it.serverUrl) } ?: AuthState.SignedOut())
    val state: StateFlow<AuthState> = _state.asStateFlow()

    val serverUrl: String? get() = session?.serverUrl

    /** Discovers the server, registers the app there and returns the URL to open in a Custom Tab. */
    suspend fun begin(serverInput: String): String {
        val server = normalizeServerUrl(serverInput) ?: throw OAuthException("invalid_url", "Enter the server's address, like vitals.example.com.")
        val meta = oauth.discover(server)
        val clientId = pending.getString(clientKey(server), null) ?: oauth.register(meta).also {
            pending.edit { putString(clientKey(server), it) }
        }
        val pkce = Pkce.generate()
        val state = randomToken()
        pending.edit {
            putString("server", server)
            putString("issuer", meta.issuer)
            putString("token_endpoint", meta.tokenEndpoint)
            putString("revocation_endpoint", meta.revocationEndpoint)
            putString("client_id", clientId)
            putString("verifier", pkce.verifier)
            putString("state", state)
        }
        return oauth.authorizationUrl(meta, clientId, pkce, state)
    }

    /** Finishes signing in from the redirect to `dev.dvjn.vitals:/oauth`. */
    suspend fun complete(redirect: Uri) {
        val expected = pending.getString("state", null)
        val got = redirect.getQueryParameter("state")
        if (expected == null || got != expected) throw OAuthException("invalid_state", "That sign-in wasn't started here. Sign in again.")
        val issuer = redirect.getQueryParameter("iss")
        if (issuer != null && issuer.trimEnd('/') != pending.getString("issuer", "")!!.trimEnd('/')) {
            throw OAuthException("invalid_issuer", "The answer came from another server. Sign in again.")
        }
        redirect.getQueryParameter("error")?.let { error ->
            clearPending()
            throw OAuthException(error, if (error == "access_denied") "Access was denied." else "Sign-in failed: $error.")
        }
        val code = redirect.getQueryParameter("code") ?: throw OAuthException("invalid_request", "The server sent no code.")
        val server = pending.getString("server", null)!!
        val tokenEndpoint = pending.getString("token_endpoint", null)!!
        val clientId = pending.getString("client_id", null)!!
        withTokenRequest {
            val tokens = try {
                oauth.exchangeCode(tokenEndpoint, clientId, code, pending.getString("verifier", null)!!)
            } catch (e: OAuthException) {
                if (e.error == "invalid_client") pending.edit { remove(clientKey(server)) }
                throw e
            }
            val s = Session(
                serverUrl = server,
                tokenEndpoint = tokenEndpoint,
                revocationEndpoint = pending.getString("revocation_endpoint", null),
                clientId = clientId,
                accessToken = tokens.accessToken,
                refreshToken = tokens.refreshToken ?: throw OAuthException("invalid_response", "The server sent no refresh token."),
                expiresAtEpochSecond = tokens.expiresAt(now()).epochSecond,
            )
            clearPending()
            set(s)
        }
    }

    /** A current access token, refreshed when it's within a minute of expiring or [stale] was sent and refused. */
    suspend fun accessToken(stale: String? = null): String = withTokenRequest {
        val s = session ?: throw SignedOutException()
        val fresh = s.accessToken != stale && Instant.ofEpochSecond(s.expiresAtEpochSecond).isAfter(now().plusSeconds(60))
        if (fresh) return@withTokenRequest s.accessToken
        val tokens = try {
            oauth.refresh(s.tokenEndpoint, s.clientId, s.refreshToken)
        } catch (e: OAuthException) {
            if (e.error == "invalid_grant" || e.error == "invalid_client") {
                set(null, "Your session ended. Sign in again.")
                throw SignedOutException()
            }
            throw e
        }
        val next = s.copy(
            accessToken = tokens.accessToken,
            refreshToken = tokens.refreshToken ?: s.refreshToken,
            expiresAtEpochSecond = tokens.expiresAt(now()).epochSecond,
        )
        set(next)
        next.accessToken
    }

    /** Revokes the session's tokens at the server, as far as it can, and forgets them. */
    suspend fun signOut() = mutex.withLock {
        val s = session ?: return@withLock
        s.revocationEndpoint?.let { runCatching { oauth.revoke(it, s.clientId, s.refreshToken) } }
        set(null)
    }

    /** Waits its turn, which can be cancelled, then runs [block], which can't. */
    private suspend fun <T> withTokenRequest(block: suspend () -> T): T =
        mutex.withLock { withContext(NonCancellable) { block() } }

    private fun set(s: Session?, message: String? = null) {
        session = s
        if (s == null) store.clear() else store.save(s)
        _state.value = if (s == null) AuthState.SignedOut(message) else AuthState.SignedIn(s.serverUrl)
    }

    private fun clearPending() {
        pending.edit {
            remove("state")
            remove("verifier")
        }
    }

    private fun clientKey(server: String) = "client_id:$server"
}
