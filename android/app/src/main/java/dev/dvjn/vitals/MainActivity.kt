package dev.dvjn.vitals

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.browser.customtabs.CustomTabsIntent
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.core.net.toUri
import androidx.lifecycle.lifecycleScope
import dev.dvjn.vitals.auth.AuthState
import dev.dvjn.vitals.ui.HomeScreen
import dev.dvjn.vitals.ui.SignInScreen
import dev.dvjn.vitals.ui.theme.VitalsTheme
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch

/** Where linking a provider in the Custom Tab ended: `dev.dvjn.vitals:/connections?provider=&result=`. */
data class ConnectionReturn(val provider: String, val result: String)

/** What came back through redirects, for the pages to show. */
class UiState {
    val signingIn = MutableStateFlow(false)
    val signInError = MutableStateFlow<String?>(null)
    val connectionReturn = MutableStateFlow<ConnectionReturn?>(null)
}

class MainActivity : ComponentActivity() {
    private val ui = UiState()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val container = (application as VitalsApp).container
        if (container.auth.state.value is AuthState.SignedIn) container.scheduleSync()
        setContent {
            val auth by container.auth.state.collectAsState()
            VitalsTheme {
                when (val a = auth) {
                    is AuthState.SignedOut -> SignInScreen(container, ui, a.message)
                    is AuthState.SignedIn -> HomeScreen(
                        container, ui,
                        onSettings = { startActivity(Intent(this, SettingsActivity::class.java)) },
                        onError = { startActivity(Intent(this, ErrorActivity::class.java)) },
                    )
                }
            }
        }
        if (savedInstanceState == null) handle(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handle(intent)
    }

    /** The redirects back from the Custom Tab: `dev.dvjn.vitals:/oauth` and `dev.dvjn.vitals:/connections`. */
    private fun handle(intent: Intent?) {
        val uri = intent?.data ?: return
        if (uri.scheme != "dev.dvjn.vitals") return
        val container = (application as VitalsApp).container
        when (uri.path) {
            "/oauth" -> lifecycleScope.launch {
                ui.signingIn.value = true
                try {
                    container.auth.complete(uri)
                    container.scheduleSync()
                    ui.signInError.value = null
                } catch (e: Exception) {
                    ui.signInError.value = e.message ?: "Sign-in failed."
                } finally {
                    ui.signingIn.value = false
                }
            }
            "/connections" -> {
                ui.connectionReturn.value = ConnectionReturn(
                    uri.getQueryParameter("provider") ?: "",
                    uri.getQueryParameter("result") ?: "failed",
                )
            }
        }
    }
}

/** Opens a URL in a Custom Tab, or the browser when no browser offers one. */
fun openInTab(context: Context, url: String): Boolean = try {
    CustomTabsIntent.Builder().setShowTitle(true).build().launchUrl(context, url.toUri())
    true
} catch (_: ActivityNotFoundException) {
    try {
        context.startActivity(Intent(Intent.ACTION_VIEW, url.toUri()))
        true
    } catch (_: ActivityNotFoundException) {
        false
    }
}
