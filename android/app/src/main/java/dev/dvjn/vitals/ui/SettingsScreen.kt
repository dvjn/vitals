package dev.dvjn.vitals.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.BuildConfig
import dev.dvjn.vitals.ui.theme.GroupCard
import dev.dvjn.vitals.ui.theme.SectionTitle
import dev.dvjn.vitals.ui.theme.groupItemColors
import kotlinx.coroutines.launch

private val intervals = listOf(15L to "15 min", 60L to "1 hour", 360L to "6 hours")

/** How often the background sync runs, in a sentence: `every hour`. */
fun intervalPhrase(minutes: Long): String = when {
    minutes == 60L -> "every hour"
    minutes % 60 == 0L -> "every ${minutes / 60} hours"
    else -> "every $minutes minutes"
}

@Composable
fun SettingsScreen(container: AppContainer, serverUrl: String, onBack: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    val scope = rememberCoroutineScope()
    val haptics = LocalHapticFeedback.current
    var minutes by remember { mutableLongStateOf(container.syncMinutes) }
    var confirming by rememberSaveable { mutableStateOf(false) }
    var signingOut by remember { mutableStateOf(false) }

    Screen("Settings", onBack) {
        SectionTitle("Background sync")
        GroupCard {
            SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth().padding(start = 16.dp, top = 16.dp, end = 16.dp)) {
                intervals.forEachIndexed { i, (value, label) ->
                    SegmentedButton(
                        selected = value == minutes,
                        onClick = {
                            if (value != minutes) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
                            minutes = value
                            container.syncMinutes = value
                        },
                        shape = SegmentedButtonDefaults.itemShape(i, intervals.size),
                    ) { Text(label) }
                }
            }
            Text(
                "Runs while online and the battery isn't low, as often as Android allows.",
                Modifier.padding(16.dp),
                style = MaterialTheme.typography.bodyMedium,
                color = scheme.onSurfaceVariant,
            )
        }

        SectionTitle("Server")
        GroupCard {
            ListItem(
                colors = groupItemColors(),
                headlineContent = { Text("Address") },
                supportingContent = { Text(serverUrl.substringAfter("://")) },
            )
            ListItem(
                modifier = Modifier.clickable(enabled = !signingOut) { confirming = true },
                colors = groupItemColors(),
                headlineContent = { Text(if (signingOut) "Signing out…" else "Sign out", color = scheme.error) },
                supportingContent = { Text("Revokes this app's access at the server and forgets what it has sent.") },
            )
        }

        DebugPanel(container)

        Text(
            "Vitals ${BuildConfig.VERSION_NAME}${if (BuildConfig.DEBUG) " · debug" else ""}",
            Modifier.padding(16.dp),
            style = MaterialTheme.typography.bodySmall,
            color = scheme.onSurfaceVariant,
        )
    }

    if (confirming) {
        AlertDialog(
            onDismissRequest = { confirming = false },
            title = { Text("Sign out?") },
            text = { Text("The app stops syncing and forgets what it has sent. Records on the server stay.") },
            confirmButton = {
                TextButton(onClick = {
                    confirming = false
                    signingOut = true
                    scope.launch { container.signOut() }
                }) { Text("Sign out", color = scheme.error) }
            },
            dismissButton = { TextButton(onClick = { confirming = false }) { Text("Cancel", color = scheme.onSurface) } },
        )
    }
}
