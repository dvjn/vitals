package dev.dvjn.vitals.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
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
import dev.dvjn.vitals.ui.theme.GroupCard
import dev.dvjn.vitals.ui.theme.QuietButton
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

/** The sync interval, Health Connect's permissions, the server and Sign out, and the last error when there is one. */
@Composable
fun SettingsScreen(
    container: AppContainer,
    access: AccessState,
    serverUrl: String,
    onBack: () -> Unit,
    onHealth: () -> Unit,
    onError: () -> Unit,
) {
    val scheme = MaterialTheme.colorScheme
    val scope = rememberCoroutineScope()
    val haptics = LocalHapticFeedback.current
    val state by container.syncState.state.collectAsState()
    var minutes by remember { mutableLongStateOf(container.syncMinutes) }
    var confirming by rememberSaveable { mutableStateOf(false) }
    var signingOut by remember { mutableStateOf(false) }

    Screen("Settings", onBack) {
        SectionTitle("Sync")
        GroupCard {
            ListItem(
                colors = groupItemColors(),
                headlineContent = { Text("Sync interval") },
                supportingContent = {
                    SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth().padding(top = 12.dp)) {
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
                },
            )
            access.access?.let { a ->
                ListItem(
                    modifier = Modifier.clickable(onClick = onHealth),
                    colors = groupItemColors(),
                    headlineContent = { Text("Health Connect permissions") },
                    supportingContent = { HealthConnectStatus(a) },
                    trailingContent = { Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null) },
                )
            }
            if (state.lastErrorTrace != null) {
                ListItem(
                    modifier = Modifier.clickable(onClick = onError),
                    colors = groupItemColors(),
                    headlineContent = { Text("Last error") },
                    supportingContent = { Text(formatWhen(state.lastErrorAt)) },
                    trailingContent = { Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null) },
                )
            }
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
            )
        }

        DebugPanel(container)
    }

    if (confirming) {
        AlertDialog(
            onDismissRequest = { confirming = false },
            title = { Text("Sign out?") },
            text = { Text("The app stops syncing and forgets what it has sent. Records on the server stay.") },
            confirmButton = {
                QuietButton("Sign out", {
                    confirming = false
                    signingOut = true
                    scope.launch { container.signOut() }
                }, color = scheme.error)
            },
            dismissButton = { QuietButton("Cancel", { confirming = false }) },
        )
    }
}
