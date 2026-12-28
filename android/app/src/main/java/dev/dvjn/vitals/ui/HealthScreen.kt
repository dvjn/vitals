package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.TextButton
import androidx.compose.material3.Button
import androidx.compose.material3.ListItem
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.health.connect.client.HealthConnectClient
import dev.dvjn.vitals.ui.theme.GroupCard
import dev.dvjn.vitals.ui.theme.StatusText
import dev.dvjn.vitals.ui.theme.Tone
import dev.dvjn.vitals.ui.theme.groupItemColors

/** What the app may read from Health Connect, and the way to allow the rest. */
@Composable
fun HealthScreen(state: AccessState, onBack: () -> Unit) {
    val context = LocalContext.current
    Screen("Health Connect", onBack) {
        val a = state.access ?: return@Screen
        if (!a.available) {
            val update = a.sdk == HealthConnectClient.SDK_UNAVAILABLE_PROVIDER_UPDATE_REQUIRED
            GroupCard {
                ListItem(
                    colors = groupItemColors(),
                    headlineContent = { Text("Health Connect") },
                    supportingContent = { StatusText(if (update) "Needs an update" else "Not installed", Tone.Bad) },
                )
            }
            Button(onClick = { openHealthConnectStore(context) }, modifier = Modifier.padding(top = 8.dp)) {
                Text(if (update) "Update Health Connect" else "Get Health Connect")
            }
            return@Screen
        }
        GroupCard {
            AccessItem(a.allowed.size == a.types.size, "Record types", "${a.allowed.size} of ${a.types.size} allowed")
            AccessItem(a.history, "Past data", if (a.history) "All history" else "Last 30 days only")
            AccessItem(a.backgroundOk, "Background sync", if (a.backgroundOk) "Allowed" else "Off: syncs only while open")
        }
        Row(
            Modifier.padding(top = 8.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            // After two refusals Health Connect stops asking; the rest is then allowed in its own settings.
            if (a.missing.isNotEmpty()) Button(onClick = state.request) { Text("Allow access") }
            TextButton(onClick = { openHealthConnect(context) }) { Text("Open Health Connect") }
        }
    }
}

@Composable
private fun AccessItem(ok: Boolean, headline: String, status: String) {
    ListItem(
        colors = groupItemColors(),
        headlineContent = { Text(headline) },
        supportingContent = { StatusText(status, if (ok) Tone.Good else Tone.Bad) },
    )
}
