package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.openInTab
import dev.dvjn.vitals.ui.theme.LeanShape
import dev.dvjn.vitals.ui.theme.Mark
import dev.dvjn.vitals.ui.theme.accent
import kotlinx.coroutines.launch

@Composable
fun SignInScreen(container: AppContainer, ui: UiState, signedOutMessage: String?) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val scheme = MaterialTheme.colorScheme
    var server by rememberSaveable { mutableStateOf(container.auth.serverUrl ?: "") }
    var starting by remember { mutableStateOf(false) }
    val signingIn by ui.signingIn.collectAsState()
    val signInError by ui.signInError.collectAsState()
    val error = signInError ?: signedOutMessage

    fun start() {
        if (server.isBlank() || starting || signingIn) return
        starting = true
        ui.signInError.value = null
        scope.launch {
            try {
                val url = container.auth.begin(server)
                if (!openInTab(context, url)) ui.signInError.value = "No browser is installed. Install one to sign in."
            } catch (e: Exception) {
                ui.signInError.value = e.message ?: "The server couldn't be reached. Check the address."
            } finally {
                starting = false
            }
        }
    }

    // Centred while it fits; scrolls above the keyboard and under large fonts when it doesn't.
    Box(Modifier.fillMaxSize().safeDrawingPadding(), contentAlignment = Alignment.Center) {
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(24.dp)) {
            Mark(size = 56.dp)
            Spacer(Modifier.height(16.dp))
            Text("Vitals", style = MaterialTheme.typography.displayMedium)
            Text(
                "Sends this phone's Health Connect records to your vitals server.",
                style = MaterialTheme.typography.bodyLarge,
                color = scheme.onSurfaceVariant,
            )
            Spacer(Modifier.height(32.dp))
            OutlinedTextField(
                value = server,
                onValueChange = { server = it },
                modifier = Modifier.fillMaxWidth(),
                label = { Text("Server") },
                placeholder = { Text("vitals.example.com") },
                supportingText = error?.let { { Text(it) } },
                isError = error != null,
                singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Go, autoCorrectEnabled = false),
                keyboardActions = KeyboardActions(onGo = { start() }),
                colors = OutlinedTextFieldDefaults.colors(
                    focusedBorderColor = scheme.accent,
                    focusedLabelColor = scheme.accent,
                    cursorColor = scheme.accent,
                ),
            )
            Spacer(Modifier.height(16.dp))
            Button(onClick = ::start, enabled = server.isNotBlank() && !starting && !signingIn, shape = LeanShape) {
                Text(
                    when {
                        signingIn -> "Signing in…"
                        starting -> "Finding server…"
                        else -> "Sign in"
                    },
                )
            }
            Spacer(Modifier.height(24.dp))
            Text(
                "Signing in opens your server in a browser tab, then asks you to allow this app to add records and read your connections.",
                style = MaterialTheme.typography.bodySmall,
                color = scheme.onSurfaceVariant,
            )
        }
    }
}
