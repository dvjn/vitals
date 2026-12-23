package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.health.connect.client.HealthConnectClient
import dev.dvjn.vitals.health.RECORD_TYPES
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.FieldRow
import dev.dvjn.vitals.ui.theme.LabelText
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.PrimaryButton
import dev.dvjn.vitals.ui.theme.Rule
import dev.dvjn.vitals.ui.theme.SecondaryButton
import dev.dvjn.vitals.ui.theme.SectionLabel
import dev.dvjn.vitals.ui.theme.VCard
import dev.dvjn.vitals.ui.theme.Vitals

/** What the app may read from Health Connect, type by type, and the way to allow more. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun HealthScreen(state: AccessState, onBack: () -> Unit) {
    val context = LocalContext.current
    val c = Vitals.colors
    Screen("Health Connect", onBack) {
        val a = state.access ?: return@Screen
        if (!a.available) {
            HealthConnectMissing(a)
            return@Screen
        }
        VCard {
            FieldRow("Record types", "${a.allowed.size} of ${a.types.size} allowed")
            Rule()
            FieldRow("History", if (a.history) "All of it" else "30 days before access", if (a.history) c.fg else c.mute)
            Rule()
            FieldRow("Background", if (a.background) "Allowed" else "Off", if (a.background) c.fg else c.mute)
            if (!a.background) BodyText("With background access off, the app syncs only while it's open.", color = c.mute, style = Meta)
        }
        if (a.missing.isNotEmpty() && state.asked) {
            BodyText(
                "Some access is still off. After two refusals Health Connect stops asking; turn it on in Health Connect instead.",
                color = c.danger,
                style = Meta,
            )
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (a.missing.isNotEmpty()) PrimaryButton("Allow Access", onClick = state.request)
            SecondaryButton("Open Health Connect", onClick = { openHealthConnect(context) })
        }
        SectionLabel("Record types")
        VCard {
            RECORD_TYPES.forEachIndexed { i, t ->
                if (i > 0) Rule()
                val status = when {
                    t.kind in a.unsupported -> "Not on this phone"
                    t.readPermission in a.granted -> "Allowed"
                    else -> "Off"
                }
                TypeRow(t.label, status, on = status == "Allowed")
            }
        }
    }
}

@Composable
private fun TypeRow(label: String, status: String, on: Boolean) {
    val c = Vitals.colors
    Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
        BodyText(label, Modifier.weight(1f), color = if (on) c.fg else c.mute)
        LabelText(status, color = if (on) c.accentText else c.mute)
    }
}

/** Health Connect isn't installed, or is too old to read from. */
@Composable
fun HealthConnectMissing(a: Access) {
    val context = LocalContext.current
    val update = a.sdk == HealthConnectClient.SDK_UNAVAILABLE_PROVIDER_UPDATE_REQUIRED
    VCard {
        LabelText("Health Connect")
        BodyText(
            if (update) "Health Connect needs an update before the app can read from it."
            else "Health Connect isn't on this phone. Install it, then come back.",
        )
        PrimaryButton(if (update) "Update Health Connect" else "Get Health Connect", onClick = { openHealthConnectStore(context) })
    }
}
