package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.FieldRow
import dev.dvjn.vitals.ui.theme.LabelText
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.SecondaryButton
import dev.dvjn.vitals.ui.theme.VCard
import dev.dvjn.vitals.ui.theme.Vitals
import kotlinx.coroutines.launch

private val intervals = listOf(15L to "15 min", 60L to "1 hour", 360L to "6 hours")

@Composable
fun SettingsScreen(container: AppContainer, serverUrl: String) {
    val c = Vitals.colors
    val scope = rememberCoroutineScope()
    var minutes by remember { mutableLongStateOf(container.syncMinutes) }
    var signingOut by remember { mutableStateOf(false) }

    VCard {
        LabelText("Server")
        FieldRow("Address", serverUrl.substringAfter("://"))
    }
    VCard {
        LabelText("Background sync")
        BodyText("Syncs while online and the battery isn't low, as often as Android allows up to:", color = c.mute, style = Meta)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            intervals.forEach { (m, label) ->
                SecondaryButton(label, color = if (m == minutes) c.accentText else c.mute, onClick = {
                    minutes = m
                    container.syncMinutes = m
                })
            }
        }
    }
    DebugPanel(container)
    VCard {
        LabelText("Sign out")
        BodyText("Signing out revokes this app's access at the server and forgets what it has sent.", color = c.mute, style = Meta)
        SecondaryButton(if (signingOut) "Signing Out…" else "Sign Out", enabled = !signingOut, color = c.danger, onClick = {
            signingOut = true
            scope.launch { container.signOut() }
        })
    }
}
