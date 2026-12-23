package dev.dvjn.vitals.ui

import android.Manifest
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.health.RECORD_TYPES
import dev.dvjn.vitals.sync.KindState
import dev.dvjn.vitals.sync.SyncProgress
import dev.dvjn.vitals.sync.SyncState
import dev.dvjn.vitals.ui.theme.GroupCard
import dev.dvjn.vitals.ui.theme.LeanShape
import dev.dvjn.vitals.ui.theme.Mark
import dev.dvjn.vitals.ui.theme.SectionTitle
import dev.dvjn.vitals.ui.theme.accent
import dev.dvjn.vitals.ui.theme.groupItemColors

/**
 * The app's main screen: a status card with where the sync stands and the
 * one thing to do about it, then the sources that feed the server and what
 * each kind has sent from this phone.
 */
@Composable
fun HomeScreen(
    container: AppContainer,
    ui: UiState,
    access: AccessState,
    snackbar: SnackbarHostState,
    serverUrl: String,
    onHealth: () -> Unit,
    onError: () -> Unit,
    onSettings: () -> Unit,
) {
    val state by container.syncState.state.collectAsState()
    val progress by container.sync.progress.collectAsState()
    val a = access.access
    val syncNow = rememberSyncNow(container)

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
        val p = progress
        when {
            a == null -> Unit
            !a.available -> HealthConnectMissing(a)
            a.allowed.isEmpty() -> NoAccess(access, serverUrl)
            p != null -> Syncing(p)
            state.lastError != null -> Failed(state, a, onError, onHealth, syncNow)
            else -> Synced(state, container.syncMinutes, a, syncNow)
        }

        SectionTitle("Sources")
        GroupCard {
            if (a != null && a.available) HealthConnectSource(a, onHealth)
            Connections(container, ui, snackbar)
        }

        if (a != null && a.allowed.isNotEmpty() || state.kinds.isNotEmpty()) {
            SectionTitle("Sent per kind")
            Sent(state)
        }
    }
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

/** The status card: volt when all is well or under way, the error colours when the last run failed. */
@Composable
private fun StatusCard(container: Color, content: Color, body: @Composable ColumnScope.() -> Unit) {
    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = container, contentColor = content)) {
        Column(Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(4.dp), content = body)
    }
}

/** The screen's main action, in the app's leaning shape; dark on the volt card. */
@Composable
private fun MainButton(text: String, onClick: () -> Unit, onVolt: Boolean = false) {
    val scheme = MaterialTheme.colorScheme
    Button(
        onClick = onClick,
        shape = LeanShape,
        colors = if (onVolt) {
            ButtonDefaults.buttonColors(containerColor = scheme.onPrimaryContainer, contentColor = scheme.primaryContainer)
        } else {
            ButtonDefaults.buttonColors()
        },
    ) { Text(text) }
}

/** Nothing may be read yet: the first thing to do after signing in. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun NoAccess(access: AccessState, serverUrl: String) {
    val context = LocalContext.current
    val scheme = MaterialTheme.colorScheme
    StatusCard(scheme.surfaceContainerLow, scheme.onSurface) {
        Text("Allow access to start", style = MaterialTheme.typography.headlineSmall)
        Text(
            "Vitals reads the Health Connect records you allow, all of their history, and sends them to ${serverUrl.substringAfter("://")} and nowhere else.",
            style = MaterialTheme.typography.bodyMedium,
            color = scheme.onSurfaceVariant,
        )
        if (access.asked) {
            Text(
                "Access is still off. After two refusals Health Connect stops asking; turn it on in Health Connect instead.",
                style = MaterialTheme.typography.bodySmall,
                color = scheme.error,
            )
        }
        Spacer(Modifier.height(8.dp))
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            MainButton("Allow access", access.request)
            if (access.asked) OutlinedButton(onClick = { openHealthConnect(context) }) { Text("Open Health Connect") }
        }
    }
}

/** A run in progress: the week of history being sent and the types done in it, or the type whose changes are read. */
@Composable
private fun Syncing(p: SyncProgress) {
    val scheme = MaterialTheme.colorScheme
    StatusCard(scheme.primaryContainer, scheme.onPrimaryContainer) {
        Text(if (p.week != null) "Sending history" else "Syncing", style = MaterialTheme.typography.labelLarge)
        Text(p.week ?: p.label.ifBlank { "Starting" }, style = MaterialTheme.typography.displaySmall)
        Spacer(Modifier.height(8.dp))
        val fraction = if (p.steps > 0) (p.step - 1).coerceAtLeast(0) / p.steps.toFloat() else null
        val track = scheme.onPrimaryContainer.copy(alpha = 0.2f)
        if (fraction != null) {
            LinearProgressIndicator(
                progress = { fraction },
                modifier = Modifier.fillMaxWidth(),
                color = scheme.onPrimaryContainer,
                trackColor = track,
                drawStopIndicator = {},
            )
        } else {
            LinearProgressIndicator(Modifier.fillMaxWidth(), color = scheme.onPrimaryContainer, trackColor = track)
        }
        Spacer(Modifier.height(8.dp))
        if (p.week != null && p.steps > 0) {
            Text(
                "${p.label} · ${p.step - 1} of ${formatCount(p.steps.toLong(), "type")} done this week",
                style = MaterialTheme.typography.bodyMedium,
            )
        } else if (p.steps > 0) {
            Text("Type ${p.step} of ${p.steps}", style = MaterialTheme.typography.bodyMedium)
        }
        Text("${formatCount(p.sentThisRun, "record")} sent. It carries on with the app closed.", style = MaterialTheme.typography.bodySmall)
    }
}

/** The last run went through: when, what has been sent, and when the next one comes. */
@Composable
private fun Synced(state: SyncState, minutes: Long, a: Access, onSync: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    val records = state.kinds.values.sumOf { it.recordsSent }
    val deletions = state.kinds.values.sumOf { it.deletionsSent }
    val pending = a.allowed.count { state.kinds[it.kind]?.exhausted != true }
    StatusCard(scheme.primaryContainer, scheme.onPrimaryContainer) {
        Text("Last sync", style = MaterialTheme.typography.labelLarge)
        Text(if (state.lastSuccessAt == null) "Not yet" else formatWhen(state.lastSuccessAt), style = MaterialTheme.typography.displaySmall)
        Text(
            listOfNotNull(
                "${formatCount(records, "record")} sent",
                formatCount(deletions, "deletion").takeIf { deletions > 0 },
            ).joinToString(" · "),
            style = MaterialTheme.typography.bodyMedium,
        )
        Text(
            listOfNotNull(
                pendingHistory(state, pending),
                if (a.backgroundOk) "Syncs in the background ${intervalPhrase(minutes)}."
                else "Syncs only while open: background access is off.",
            ).joinToString(" "),
            style = MaterialTheme.typography.bodySmall,
        )
        Spacer(Modifier.height(12.dp))
        MainButton("Sync now", onSync, onVolt = true)
    }
}

/** While history is still being sent and no run is under way: how far back it has got. */
private fun pendingHistory(state: SyncState, pending: Int): String? = when {
    pending == 0 -> null
    state.historyThrough != null -> "History is sent back to ${formatDay(state.historyThrough)}; the next run carries on."
    else -> "History of ${formatCount(pending.toLong(), "type")} is still to send; the next run carries on."
}

/** The last run failed: what went wrong, another go, and the way to the access it lacks or to its trace. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Failed(state: SyncState, a: Access, onDetails: () -> Unit, onHealth: () -> Unit, onSync: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    StatusCard(scheme.errorContainer, scheme.onErrorContainer) {
        Text("Last run failed", style = MaterialTheme.typography.labelLarge)
        Text(formatWhen(state.lastErrorAt ?: state.lastRunAt), style = MaterialTheme.typography.displaySmall)
        Text(state.lastError ?: "", style = MaterialTheme.typography.bodyMedium)
        Text("Last sync that went through: ${formatWhenInline(state.lastSuccessAt)}.", style = MaterialTheme.typography.bodySmall)
        Spacer(Modifier.height(12.dp))
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            MainButton("Sync now", onSync)
            val quiet = ButtonDefaults.outlinedButtonColors(contentColor = scheme.onErrorContainer)
            if (a.missing.isNotEmpty()) OutlinedButton(onClick = onHealth, colors = quiet) { Text("Review access") }
            else if (state.lastErrorTrace != null) OutlinedButton(onClick = onDetails, colors = quiet) { Text("Details") }
        }
    }
}

/** Health Connect as a source: what's allowed at a glance, opening its screen. */
@Composable
private fun HealthConnectSource(a: Access, onOpen: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    ListItem(
        modifier = Modifier.clickable(onClick = onOpen),
        colors = groupItemColors(),
        headlineContent = { Text("Health Connect") },
        supportingContent = {
            Text(
                listOfNotNull(
                    "This phone",
                    "${a.allowed.size} of ${a.types.size} types",
                    if (a.history) "all history" else "30 days of history",
                    "background off".takeIf { !a.backgroundOk },
                ).joinToString(" · "),
            )
        },
        trailingContent = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                when {
                    a.allowed.isEmpty() -> Text("Off")
                    a.missing.isEmpty() -> Text("Allowed", color = scheme.accent)
                    else -> Text("Partial", color = scheme.error)
                }
                Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null)
            }
        },
    )
}

/** What each kind has sent and what the server made of it. */
@Composable
private fun Sent(state: SyncState) {
    val scheme = MaterialTheme.colorScheme
    val synced = RECORD_TYPES.mapNotNull { t -> state.kinds[t.kind]?.let { t.label to it } }
    val rows = synced.filter { (_, k) -> k.recordsSent + k.deletionsSent > 0 }
    GroupCard {
        rows.forEach { (label, k) -> KindItem(label, k) }
        val empty = synced.size - rows.size
        val note = when {
            synced.isEmpty() -> "Nothing sent yet."
            rows.isEmpty() -> "Health Connect holds no records yet."
            empty > 0 -> "${formatCount(empty.toLong(), "more allowed kind")} with no records in Health Connect."
            else -> null
        }
        if (note != null) {
            Text(note, Modifier.padding(16.dp), style = MaterialTheme.typography.bodyMedium, color = scheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun KindItem(label: String, k: KindState) {
    val scheme = MaterialTheme.colorScheme
    ListItem(
        colors = groupItemColors(),
        headlineContent = { Text(label) },
        supportingContent = {
            val r = k.result
            val made = listOf(r.created to "new", r.changed to "changed", r.unchanged to "unchanged", r.deleted to "deleted")
                .filter { it.first > 0 }
                .joinToString(" · ") { "${formatCount(it.first)} ${it.second}" }
            Column {
                if (made.isNotEmpty()) Text(made)
                when {
                    k.exhausted -> Text("All history sent · ${formatWhenInline(k.lastSyncAt)}")
                    k.historyBefore != null -> Text("History back to ${formatDay(k.historyBefore)}", color = scheme.accent)
                }
            }
        },
        trailingContent = {
            Text(formatCount(k.recordsSent + k.deletionsSent), style = MaterialTheme.typography.titleMedium, color = scheme.onSurface)
        },
    )
}
