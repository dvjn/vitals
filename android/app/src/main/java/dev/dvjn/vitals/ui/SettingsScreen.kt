package dev.dvjn.vitals.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.selection.selectable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ExitToApp
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import dev.dvjn.vitals.AppContainer
import kotlinx.coroutines.launch

private val intervals = listOf(15L to "Every 15 minutes", 60L to "Every hour", 360L to "Every 6 hours")

/** The sync interval, the last error when there is one, and the server with Sign out. */
@Composable
fun SettingsScreen(container: AppContainer, serverUrl: String, onBack: () -> Unit, onError: () -> Unit) {
    val state by container.syncState.state.collectAsState()
    var minutes by remember { mutableLongStateOf(container.syncMinutes) }
    var confirming by rememberSaveable { mutableStateOf(false) }
    var signingOut by remember { mutableStateOf(false) }

    Page("Settings", onBack) {
        SectionTitle("Sync")
        OutlinedCard {
            intervals.forEach { (value, label) ->
                ListItem(
                    modifier = Modifier.selectable(selected = value == minutes, role = Role.RadioButton) {
                        minutes = value
                        container.syncMinutes = value
                    },
                    leadingContent = { RadioButton(selected = value == minutes, onClick = null) },
                ) { Text(label) }
            }
        }
        if (state.lastErrorTrace != null) {
            OutlinedCard {
                ListItem(
                    modifier = Modifier.clickable(onClick = onError),
                    leadingContent = { Icon(Icons.Filled.Warning, contentDescription = null) },
                    supportingContent = { Text(formatWhen(state.lastErrorAt)) },
                    trailingContent = { Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null) },
                ) { Text("Last error") }
            }
        }
        SectionTitle("Server")
        OutlinedCard {
            ListItem(
                leadingContent = { Icon(Icons.Filled.Home, contentDescription = null) },
                supportingContent = { Text(serverUrl.substringAfter("://")) },
            ) { Text("Address") }
            ListItem(
                modifier = Modifier.clickable(enabled = !signingOut) { confirming = true },
                leadingContent = { Icon(Icons.AutoMirrored.Filled.ExitToApp, contentDescription = null) },
            ) { Text(if (signingOut) "Signing out…" else "Sign out") }
        }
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
                    // Outlives the page, so leaving it doesn't stop the sign-out halfway.
                    container.scope.launch { container.signOut() }
                }, shape = MaterialTheme.shapes.small) { Text("Sign out") }
            },
            dismissButton = { TextButton(onClick = { confirming = false }, shape = MaterialTheme.shapes.small) { Text("Cancel") } },
        )
    }
}
