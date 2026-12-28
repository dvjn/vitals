package dev.dvjn.vitals

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import dev.dvjn.vitals.auth.AuthState
import dev.dvjn.vitals.ui.ErrorScreen
import dev.dvjn.vitals.ui.SettingsScreen
import dev.dvjn.vitals.ui.theme.VitalsTheme

/** Settings, over the main page; closes when the session ends, back to sign-in. */
class SettingsActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val container = (application as VitalsApp).container
        setContent {
            val auth by container.auth.state.collectAsState()
            VitalsTheme {
                when (val a = auth) {
                    is AuthState.SignedIn -> SettingsScreen(
                        container, a.serverUrl,
                        onBack = ::finish,
                        onError = { startActivity(Intent(this, ErrorActivity::class.java)) },
                    )
                    is AuthState.SignedOut -> LaunchedEffect(Unit) { finish() }
                }
            }
        }
    }
}

/** The last error, over the main page or Settings. */
class ErrorActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val container = (application as VitalsApp).container
        setContent { VitalsTheme { ErrorScreen(container, onBack = ::finish) } }
    }
}
