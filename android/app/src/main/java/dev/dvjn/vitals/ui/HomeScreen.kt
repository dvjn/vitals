package dev.dvjn.vitals.ui

import android.Manifest
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.unit.dp
import androidx.health.connect.client.HealthConnectClient
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.sync.SyncProgress
import dev.dvjn.vitals.ui.theme.GroupCard
import dev.dvjn.vitals.ui.theme.Mark
import dev.dvjn.vitals.ui.theme.PrimaryButton
import dev.dvjn.vitals.ui.theme.QuietButton
import dev.dvjn.vitals.ui.theme.SectionTitle
import dev.dvjn.vitals.ui.theme.StatusText
import dev.dvjn.vitals.ui.theme.Tone
import dev.dvjn.vitals.ui.theme.groupItemColors

/** The app's main screen: one status card with where the sync stands, then the sources that feed the server. */
@Composable
fun HomeScreen(
    container: AppContainer,
    ui: UiState,
    access: AccessState,
    snackbar: SnackbarHostState,
    onHealth: () -> Unit,
    onError: () -> Unit,
    onSettings: () -> Unit,
) {
    Screen(
        title = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Mark(size = 24.dp)
                Spacer(Modifier.width(10.dp))
                Text("Vitals")
            }
        },
        snackbar = snackbar,
        actions = { IconButton(onClick = onSettings) { Icon(Icons.Filled.Settings, contentDescription = "Settings") } },
    ) {
        Status(container, access, onError)
        SectionTitle("Sources")
        GroupCard {
            access.access?.let { HealthConnectSource(it, onHealth) }
            Connections(container, ui, snackbar)
        }
    }
}

/** The status card's three states. */
private enum class Kind { Fine, Busy, Attention }

/** The status card: a state, a line about it, a progress bar while history goes, and the one thing to do. */
@Composable
private fun Status(container: AppContainer, access: AccessState, onError: () -> Unit) {
    val context = LocalContext.current
    val state by container.syncState.state.collectAsState()
    val progress by container.sync.progress.collectAsState()
    val syncNow = rememberSyncNow(container)
    val a = access.access ?: return
    val p = progress
    val pending = a.allowed.any { state.kinds[it.kind]?.exhausted != true }
    when {
        !a.available -> {
            val update = a.sdk == HealthConnectClient.SDK_UNAVAILABLE_PROVIDER_UPDATE_REQUIRED
            StatusCard(
                Kind.Attention,
                "Needs attention",
                if (update) "Health Connect needs an update." else "Health Connect isn't installed.",
            ) {
                PrimaryButton(if (update) "Update Health Connect" else "Get Health Connect", { openHealthConnectStore(context) })
            }
        }
        a.allowed.isEmpty() -> StatusCard(Kind.Attention, "Needs attention", "Vitals can't read Health Connect yet.") {
            // After two refusals Health Connect stops asking; access is then given in its own settings.
            PrimaryButton("Allow access", if (access.asked) ({ openHealthConnect(context) }) else access.request)
        }
        p != null -> Syncing(p)
        state.lastError != null -> StatusCard(
            Kind.Attention,
            "Needs attention",
            "Sync failed ${formatWhenInline(state.lastErrorAt ?: state.lastRunAt)}.",
        ) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                PrimaryButton("Sync now", syncNow)
                if (state.lastErrorTrace != null) {
                    QuietButton("Details", onError, color = MaterialTheme.colorScheme.onErrorContainer)
                }
            }
        }
        pending -> StatusCard(
            Kind.Busy,
            "Syncing history",
            state.historyThrough?.let { "Sent back to ${formatDay(it)}." } ?: "Starts with the next sync.",
        ) { OnVoltButton("Sync now", syncNow) }
        else -> StatusCard(
            Kind.Fine,
            "Up to date",
            "Synced ${formatWhenInline(state.lastSuccessAt)} · " +
                if (a.backgroundOk) "syncs ${intervalPhrase(container.syncMinutes)}" else "syncs only while open",
        ) { OnVoltButton("Sync now", syncNow) }
    }
}

/** A run in progress: the week of history being sent and how far through it, or the changes being read. */
@Composable
private fun Syncing(p: SyncProgress) {
    val scheme = MaterialTheme.colorScheme
    StatusCard(Kind.Busy, if (p.week != null) "Syncing history" else "Syncing", p.week?.let { "Week of $it" } ?: "New records") {
        val track = scheme.onPrimaryContainer.copy(alpha = 0.2f)
        if (p.steps > 0) {
            LinearProgressIndicator(
                progress = { (p.step - 1).coerceAtLeast(0) / p.steps.toFloat() },
                modifier = Modifier.fillMaxWidth(),
                color = scheme.onPrimaryContainer,
                trackColor = track,
                drawStopIndicator = {},
            )
        } else {
            LinearProgressIndicator(Modifier.fillMaxWidth(), color = scheme.onPrimaryContainer, trackColor = track)
        }
    }
}

/** Volt while all is well or under way, the error colours when something needs doing. */
@Composable
private fun StatusCard(kind: Kind, headline: String, supporting: String, action: @Composable () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    val colors = if (kind == Kind.Attention) {
        CardDefaults.cardColors(containerColor = scheme.errorContainer, contentColor = scheme.onErrorContainer)
    } else {
        CardDefaults.cardColors(containerColor = scheme.primaryContainer, contentColor = scheme.onPrimaryContainer)
    }
    Card(Modifier.fillMaxWidth(), colors = colors) {
        Column(Modifier.padding(16.dp)) {
            Text(headline, style = MaterialTheme.typography.headlineMedium)
            Text(supporting, style = MaterialTheme.typography.bodyMedium)
            Spacer(Modifier.height(16.dp))
            action()
        }
    }
}

/** The main action on the volt card: dark, as volt is the button colour elsewhere. */
@Composable
private fun OnVoltButton(text: String, onClick: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    PrimaryButton(
        text,
        onClick,
        colors = ButtonDefaults.buttonColors(containerColor = scheme.onPrimaryContainer, contentColor = scheme.primaryContainer),
    )
}

/**
 * Asks, once, to show notifications (Android 13 and newer), where a long
 * sync shows its progress; the sync starts whatever the answer.
 */
@Composable
private fun rememberSyncNow(container: AppContainer): () -> Unit {
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { }
    val haptics = LocalHapticFeedback.current
    return {
        haptics.performHapticFeedback(HapticFeedbackType.Confirm)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && !container.askedNotifications) {
            container.askedNotifications = true
            ask.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
        container.syncNow()
    }
}

/** Health Connect as a source, opening its permissions. */
@Composable
private fun HealthConnectSource(a: Access, onOpen: () -> Unit) {
    ListItem(
        modifier = Modifier.clickable(onClick = onOpen),
        colors = groupItemColors(),
        headlineContent = { Text("Health Connect") },
        supportingContent = { HealthConnectStatus(a) },
        trailingContent = { Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null) },
    )
}

/** Health Connect's state in a word: Allowed, Needs access, or Not installed. */
@Composable
fun HealthConnectStatus(a: Access) = when {
    !a.available -> StatusText("Not installed", Tone.Bad)
    a.missing.isEmpty() -> StatusText("Allowed", Tone.Good)
    else -> StatusText("Needs access", Tone.Bad)
}
