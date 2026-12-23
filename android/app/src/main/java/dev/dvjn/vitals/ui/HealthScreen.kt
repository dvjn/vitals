package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.health.connect.client.HealthConnectClient
import dev.dvjn.vitals.health.RECORD_TYPES
import dev.dvjn.vitals.ui.theme.GroupCard
import dev.dvjn.vitals.ui.theme.LeanShape
import dev.dvjn.vitals.ui.theme.SectionTitle
import dev.dvjn.vitals.ui.theme.accent
import dev.dvjn.vitals.ui.theme.groupItemColors

/** What the app may read from Health Connect, type by type, and the way to allow more. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun HealthScreen(state: AccessState, onBack: () -> Unit) {
    val context = LocalContext.current
    val scheme = MaterialTheme.colorScheme
    Screen("Health Connect", onBack) {
        val a = state.access ?: return@Screen
        if (!a.available) {
            HealthConnectMissing(a)
            return@Screen
        }
        GroupCard {
            ListItem(
                colors = groupItemColors(),
                headlineContent = { Text("Record types") },
                supportingContent = { Text("${a.allowed.size} of ${a.types.size} allowed") },
            )
            ListItem(
                colors = groupItemColors(),
                headlineContent = { Text("History") },
                supportingContent = { Text(if (a.history) "All of it" else "The 30 days before access was first allowed") },
            )
            ListItem(
                colors = groupItemColors(),
                headlineContent = { Text("Background sync") },
                supportingContent = { Text(if (a.backgroundOk) "Allowed" else "Off: the app syncs only while it's open") },
            )
        }
        if (a.missing.isNotEmpty() && state.asked) {
            Text(
                "Some access is still off. After two refusals Health Connect stops asking; turn it on in Health Connect instead.",
                Modifier.padding(horizontal = 16.dp),
                style = MaterialTheme.typography.bodySmall,
                color = scheme.error,
            )
        }
        FlowRow(Modifier.padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            if (a.missing.isNotEmpty()) Button(onClick = state.request, shape = LeanShape) { Text("Allow access") }
            OutlinedButton(onClick = { openHealthConnect(context) }) { Text("Open Health Connect", color = scheme.onSurface) }
        }
        SectionTitle("Record types")
        GroupCard {
            RECORD_TYPES.forEach { t ->
                val allowed = t.readPermission in a.granted
                ListItem(
                    colors = groupItemColors(),
                    headlineContent = { Text(t.label) },
                    trailingContent = {
                        when {
                            t.kind in a.unsupported -> Text("Not on this phone")
                            allowed -> Text("Allowed", color = scheme.accent)
                            else -> Text("Off")
                        }
                    },
                )
            }
        }
    }
}

/** Health Connect isn't installed, or is too old to read from. */
@Composable
fun HealthConnectMissing(a: Access) {
    val context = LocalContext.current
    val update = a.sdk == HealthConnectClient.SDK_UNAVAILABLE_PROVIDER_UPDATE_REQUIRED
    GroupCard {
        ListItem(
            colors = groupItemColors(),
            headlineContent = { Text(if (update) "Health Connect needs an update" else "Health Connect isn't on this phone") },
            supportingContent = { Text(if (update) "Update it, then come back." else "Install it, then come back.") },
        )
        Button(onClick = { openHealthConnectStore(context) }, Modifier.padding(start = 16.dp, bottom = 16.dp), shape = LeanShape) {
            Text(if (update) "Update Health Connect" else "Get Health Connect")
        }
    }
}
