package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.material3.AlertDialog
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.BuildConfig
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.CardShape
import dev.dvjn.vitals.ui.theme.DisplayText
import dev.dvjn.vitals.ui.theme.FieldRow
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.SecondaryButton
import dev.dvjn.vitals.ui.theme.SectionLabel
import dev.dvjn.vitals.ui.theme.Segmented
import dev.dvjn.vitals.ui.theme.VCard
import dev.dvjn.vitals.ui.theme.Vitals
import kotlinx.coroutines.launch

private val intervals = listOf(15L to "15 min", 60L to "1 hour", 360L to "6 hours")

/** How often the background sync runs, in a sentence: `every hour`. */
fun intervalPhrase(minutes: Long): String = when {
    minutes == 60L -> "every hour"
    minutes % 60 == 0L -> "every ${minutes / 60} hours"
    else -> "every $minutes minutes"
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SettingsScreen(container: AppContainer, serverUrl: String, onBack: () -> Unit) {
    val c = Vitals.colors
    val scope = rememberCoroutineScope()
    var minutes by remember { mutableLongStateOf(container.syncMinutes) }
    var confirming by rememberSaveable { mutableStateOf(false) }
    var signingOut by remember { mutableStateOf(false) }

    Screen("Settings", onBack) {
        SectionLabel("Background sync")
        VCard {
            Segmented(intervals, minutes, onSelect = {
                minutes = it
                container.syncMinutes = it
            })
            BodyText("Runs while online and the battery isn't low, as often as Android allows.", color = c.mute, style = Meta)
        }

        SectionLabel("Server")
        VCard {
            FieldRow("Address", serverUrl.substringAfter("://"))
            BodyText("Signing out revokes this app's access at the server and forgets what it has sent.", color = c.mute, style = Meta)
            SecondaryButton(if (signingOut) "Signing Out…" else "Sign Out", enabled = !signingOut, color = c.danger, onClick = { confirming = true })
        }

        DebugPanel(container)

        BodyText(
            "Vitals ${BuildConfig.VERSION_NAME}${if (BuildConfig.DEBUG) " · debug" else ""}",
            color = c.mute,
            style = Meta,
        )
    }

    if (confirming) {
        AlertDialog(
            onDismissRequest = { confirming = false },
            shape = CardShape,
            containerColor = c.card,
            title = { DisplayText("Sign out?", size = 26) },
            text = { BodyText("The app stops syncing and forgets what it has sent. Records on the server stay.", color = c.mute) },
            confirmButton = {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    SecondaryButton("Cancel", onClick = { confirming = false })
                    SecondaryButton("Sign Out", color = c.danger, onClick = {
                        confirming = false
                        signingOut = true
                        scope.launch { container.signOut() }
                    })
                }
            },
        )
    }
}
