package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.health.RECORD_TYPES
import dev.dvjn.vitals.sync.KindState
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.DisplayText
import dev.dvjn.vitals.ui.theme.LabelText
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.PrimaryButton
import dev.dvjn.vitals.ui.theme.VCard
import dev.dvjn.vitals.ui.theme.Vitals
import kotlinx.coroutines.launch

@Composable
fun StatusScreen(container: AppContainer) {
    val state by container.syncState.state.collectAsState()
    val progress by container.sync.progress.collectAsState()
    val c = Vitals.colors

    VCard(accent = true) {
        LabelText("Last sync", color = c.onAccent)
        DisplayText(formatWhen(state.lastSuccessAt), size = 40, color = c.onAccent)
        val sent = state.kinds.values.sumOf { it.recordsSent }
        BodyText("${formatCount(sent)} records and ${formatCount(state.kinds.values.sumOf { it.deletionsSent })} deletions sent", color = c.onAccent)
    }

    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(vertical = 8.dp)) {
        PrimaryButton(
            if (progress != null) "Syncing…" else "Sync Now",
            enabled = progress == null,
            onClick = {
                container.scope.launch { container.sync.run(background = false) }
            },
        )
    }
    progress?.let { BodyText(it, color = c.mute, style = Meta) }
    state.lastError?.let {
        BodyText("Last run ${formatWhen(state.lastRunAt).lowercase()}: $it", color = c.danger, style = Meta)
    }

    val synced = RECORD_TYPES.mapNotNull { t -> state.kinds[t.kind]?.let { t.label to it } }
    val rows = synced.filter { (_, k) -> k.recordsSent + k.deletionsSent > 0 || k.historyBefore != null }
    VCard {
        LabelText("Sent per kind")
        if (synced.isEmpty()) {
            BodyText("Nothing sent yet. Allow access under Health, then sync.", color = c.mute)
        }
        rows.forEach { (label, k) -> KindRow(label, k) }
        val empty = synced.size - rows.size
        if (empty > 0) BodyText("$empty more allowed kinds have no records in Health Connect.", color = c.mute, style = Meta)
    }
}

@Composable
private fun KindRow(label: String, k: KindState) {
    val c = Vitals.colors
    Column(Modifier.fillMaxWidth().padding(vertical = 4.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            BodyText(label)
            BodyText(formatCount(k.recordsSent + k.deletionsSent), color = c.fg)
        }
        val r = k.result
        BodyText(
            "${formatCount(r.created)} new · ${formatCount(r.changed)} changed · ${formatCount(r.unchanged)} unchanged · ${formatCount(r.deleted)} deleted",
            color = c.mute,
            style = Meta,
        )
        when {
            k.historyBefore != null -> BodyText("Reading history, back to ${k.historyBefore.take(10)}", color = c.accentText, style = Meta)
            k.changesToken != null -> BodyText("History sent · changes ${formatWhen(k.lastSyncAt).lowercase()}", color = c.mute, style = Meta)
        }
    }
}
