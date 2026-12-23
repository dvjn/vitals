package dev.dvjn.vitals.ui

import android.Manifest
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.health.RECORD_TYPES
import dev.dvjn.vitals.sync.KindState
import dev.dvjn.vitals.sync.SyncProgress
import dev.dvjn.vitals.sync.SyncState
import dev.dvjn.vitals.ui.theme.Badge
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.CardShape
import dev.dvjn.vitals.ui.theme.Chevron
import dev.dvjn.vitals.ui.theme.DisplayText
import dev.dvjn.vitals.ui.theme.IconAction
import dev.dvjn.vitals.ui.theme.LabelText
import dev.dvjn.vitals.ui.theme.LeadCard
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.PrimaryButton
import dev.dvjn.vitals.ui.theme.Rule
import dev.dvjn.vitals.ui.theme.SecondaryButton
import dev.dvjn.vitals.ui.theme.SectionLabel
import dev.dvjn.vitals.ui.theme.Strong
import dev.dvjn.vitals.ui.theme.Tick
import dev.dvjn.vitals.ui.theme.TickBar
import dev.dvjn.vitals.ui.theme.Tone
import dev.dvjn.vitals.ui.theme.VCard
import dev.dvjn.vitals.ui.theme.Vitals
import dev.dvjn.vitals.ui.theme.sliders

/**
 * The app's main screen: where the sync stands and the one thing to do about
 * it, then the sources that feed the server and what this phone has sent.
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

    Screen(title = null, actions = { IconAction("Settings", onSettings) { sliders(it) } }) {
        when {
            a == null -> Unit
            !a.available -> HealthConnectMissing(a)
            a.allowed.isEmpty() -> NoAccess(access, serverUrl)
            progress != null -> Syncing(progress!!, state, a)
            state.lastError != null -> Failed(state, a, onError, onHealth) { syncNow() }
            else -> Synced(state, container.syncMinutes, a) { syncNow() }
        }

        SectionLabel("Sources")
        if (a != null && a.available) HealthConnectSource(a, onHealth)
        Connections(container, ui, snackbar)

        if (a != null && a.allowed.isNotEmpty() || state.kinds.isNotEmpty()) {
            SectionLabel("Sent from this phone")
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
    return {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && !container.askedNotifications) {
            container.askedNotifications = true
            ask.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
        container.syncNow()
    }
}

/** Nothing may be read yet: the first thing to do after signing in. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun NoAccess(access: AccessState, serverUrl: String) {
    val context = LocalContext.current
    val c = Vitals.colors
    VCard {
        LabelText("Health Connect")
        DisplayText("Allow access to start", size = 34)
        BodyText(
            "Vitals reads the records you allow, all of their history, and sends them to ${serverUrl.substringAfter("://")} and nowhere else.",
            color = c.mute,
        )
        if (access.asked) {
            BodyText(
                "Access is still off. After two refusals Health Connect stops asking; turn it on in Health Connect instead.",
                color = c.danger,
                style = Meta,
            )
        }
        Spacer(Modifier.height(4.dp))
        FlowRow(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            PrimaryButton("Allow Access", onClick = access.request)
            if (access.asked) SecondaryButton("Open Health Connect", onClick = { openHealthConnect(context) })
        }
    }
}

/** A run in progress: the type it's on, how far back it has got and a tick per type. */
@Composable
private fun Syncing(p: SyncProgress, state: SyncState, a: Access) {
    val c = Vitals.colors
    val label = p.label.substringBefore(": ")
    val types = a.allowed
    val current = types.indexOfFirst { it.label == label }
    val history = p.label.endsWith("history") || types.any { state.kinds[it.kind]?.changesToken == null }
    LeadCard {
        LabelText(if (history) "Sending history" else "Syncing", color = c.onAccent)
        DisplayText(label, size = 40, color = c.onAccent, maxLines = 2)
        BodyText(
            listOfNotNull(
                p.reached?.let { "Back to ${formatDay(it)}" },
                "${formatCount(p.sentThisRun, "record")} sent",
            ).joinToString(" · "),
            color = c.onAccent,
        )
        Spacer(Modifier.height(4.dp))
        TickBar(
            types.mapIndexed { i, t ->
                when {
                    i == current -> Tick.Current
                    i < current && state.kinds[t.kind]?.changesToken != null -> Tick.Done
                    else -> Tick.Pending
                }
            },
            color = c.onAccent,
        )
        BodyText(
            if (current >= 0) "Type ${current + 1} of ${types.size}. It carries on with the app closed."
            else "It carries on with the app closed.",
            Modifier.padding(end = 16.dp),
            color = c.onAccent,
            style = Meta,
        )
    }
}

/** The last run went through: when, what has been sent, and when the next one comes. */
@Composable
private fun Synced(state: SyncState, minutes: Long, a: Access, onSync: () -> Unit) {
    val c = Vitals.colors
    val records = state.kinds.values.sumOf { it.recordsSent }
    val deletions = state.kinds.values.sumOf { it.deletionsSent }
    LeadCard {
        LabelText("Last sync", color = c.onAccent)
        DisplayText(if (state.lastSuccessAt == null) "Not yet" else formatWhen(state.lastSuccessAt), size = 44, color = c.onAccent)
        BodyText(
            listOfNotNull(
                "${formatCount(records, "record")} sent",
                formatCount(deletions, "deletion").takeIf { deletions > 0 },
            ).joinToString(" · "),
            color = c.onAccent,
        )
        val pending = a.allowed.count { state.kinds[it.kind]?.changesToken == null }
        BodyText(
            listOfNotNull(
                "History of ${formatCount(pending.toLong(), "type")} is still to send; the next run carries on.".takeIf { pending > 0 },
                if (a.backgroundOk) "Syncs in the background ${intervalPhrase(minutes)}."
                else "Syncs only while open: background access is off.",
            ).joinToString(" "),
            color = c.onAccent,
            style = Meta,
        )
        Spacer(Modifier.height(8.dp))
        PrimaryButton("Sync Now", onClick = onSync, inverse = true)
    }
}

/** The last run failed: what went wrong, another go, and the way to the access it lacks or to its trace. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Failed(state: SyncState, a: Access, onDetails: () -> Unit, onHealth: () -> Unit, onSync: () -> Unit) {
    val c = Vitals.colors
    Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min).clip(CardShape).background(c.card)) {
        Box(Modifier.width(4.dp).fillMaxHeight().background(c.danger))
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            LabelText("Last run failed", color = c.danger)
            DisplayText(formatWhen(state.lastErrorAt ?: state.lastRunAt), size = 34)
            BodyText(state.lastError ?: "")
            BodyText("Last sync that went through: ${formatWhenInline(state.lastSuccessAt)}.", color = c.mute, style = Meta)
            Spacer(Modifier.height(4.dp))
            FlowRow(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                PrimaryButton("Sync Now", onClick = onSync)
                if (a.missing.isNotEmpty()) SecondaryButton("Review Access", onClick = onHealth)
                else if (state.lastErrorTrace != null) SecondaryButton("Details", onClick = onDetails)
            }
        }
    }
}

/** Health Connect as a source: what's allowed at a glance, opening its screen. */
@Composable
private fun HealthConnectSource(a: Access, onOpen: () -> Unit) {
    val c = Vitals.colors
    val full = a.missing.isEmpty()
    Row(
        Modifier
            .fillMaxWidth()
            .clip(CardShape)
            .background(c.card)
            .clickable(role = Role.Button, onClick = onOpen)
            .padding(start = 16.dp, top = 14.dp, bottom = 14.dp, end = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            BodyText("Health Connect", style = Strong)
            BodyText(
                listOfNotNull(
                    "This phone",
                    "${a.allowed.size} of ${a.types.size} types",
                    if (a.history) "all history" else "30 days of history",
                    "background off".takeIf { !a.backgroundOk },
                ).joinToString(" · "),
                color = c.mute,
                style = Meta,
            )
        }
        when {
            a.allowed.isEmpty() -> Badge("Off", Tone.Quiet)
            full -> Badge("Allowed")
            else -> Badge("Partial", Tone.Danger)
        }
        Chevron()
    }
}

/** What each kind has sent and what the server made of it. */
@Composable
private fun Sent(state: SyncState) {
    val c = Vitals.colors
    val synced = RECORD_TYPES.mapNotNull { t -> state.kinds[t.kind]?.let { t.label to it } }
    val rows = synced.filter { (_, k) -> k.recordsSent + k.deletionsSent > 0 || k.historyBefore != null }
    VCard {
        if (rows.isEmpty()) BodyText(if (synced.isEmpty()) "Nothing sent yet." else "Health Connect holds no records yet.", color = c.mute)
        rows.forEachIndexed { i, (label, k) ->
            if (i > 0) Rule()
            KindRow(label, k)
        }
        val empty = synced.size - rows.size
        if (rows.isNotEmpty() && empty > 0) {
            Rule()
            BodyText("${formatCount(empty.toLong(), "more allowed kind")} with no records in Health Connect.", color = c.mute, style = Meta)
        }
    }
}

@Composable
private fun KindRow(label: String, k: KindState) {
    val c = Vitals.colors
    Row(
        Modifier.fillMaxWidth().padding(vertical = 2.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            BodyText(label, style = Strong)
            val r = k.result
            val made = listOf(r.created to "new", r.changed to "changed", r.unchanged to "unchanged", r.deleted to "deleted")
                .filter { it.first > 0 }
                .joinToString(" · ") { "${formatCount(it.first)} ${it.second}" }
            if (made.isNotEmpty()) BodyText(made, color = c.mute, style = Meta)
            when {
                k.historyBefore != null -> BodyText("History back to ${formatDay(k.historyBefore)}", color = c.accentText, style = Meta)
                k.changesToken != null -> BodyText("All history sent · ${formatWhenInline(k.lastSyncAt)}", color = c.mute, style = Meta)
            }
        }
        DisplayText(formatCount(k.recordsSent + k.deletionsSent), size = 22)
    }
}
