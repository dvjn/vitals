package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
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
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.DisplayText
import dev.dvjn.vitals.ui.theme.Mark
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.PrimaryButton
import dev.dvjn.vitals.ui.theme.Vitals
import kotlinx.coroutines.launch

@Composable
fun SignInScreen(container: AppContainer, ui: UiState, signedOutMessage: String?) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var server by rememberSaveable { mutableStateOf(container.auth.serverUrl ?: "") }
    var starting by remember { mutableStateOf(false) }
    val signingIn by ui.signingIn.collectAsState()
    val error by ui.signInError.collectAsState()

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
        Column(
            Modifier
                .widthIn(max = 480.dp)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 24.dp, vertical = 32.dp),
        ) {
            Mark(size = 56.dp)
            Spacer(Modifier.height(20.dp))
            DisplayText("Vitals", size = 64)
            Spacer(Modifier.height(4.dp))
            BodyText("Sends this phone's Health Connect records to your vitals server.", color = Vitals.colors.mute)
            Spacer(Modifier.height(32.dp))
            TextInput(
                label = "Server",
                value = server,
                onValueChange = { server = it },
                placeholder = "vitals.example.com",
                error = error ?: signedOutMessage,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Go, autoCorrectEnabled = false),
                onGo = ::start,
            )
            Spacer(Modifier.height(20.dp))
            PrimaryButton(
                when {
                    signingIn -> "Signing In…"
                    starting -> "Finding Server…"
                    else -> "Sign In"
                },
                onClick = ::start,
                enabled = server.isNotBlank() && !starting && !signingIn,
            )
            Spacer(Modifier.height(20.dp))
            BodyText(
                "Signing in opens your server in a browser tab, then asks you to allow this app to add records and read your connections.",
                color = Vitals.colors.mute,
                style = Meta,
            )
        }
    }
}
