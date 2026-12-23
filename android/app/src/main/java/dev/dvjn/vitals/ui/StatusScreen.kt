package dev.dvjn.vitals.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.Text
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.sp
import dev.dvjn.vitals.diagnostics.Reporter
import dev.dvjn.vitals.ui.theme.SecondaryButton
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
import kotlinx.coroutines.CancellationException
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
                container.scope.launch {
                    try {
                        container.sync.run(background = false)
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: Throwable) {
                        Reporter.error(e, "sync now")
                    }
                }
            },
        )
    }
    progress?.let { p ->
        val reached = p.reached?.let { " · back to $it" } ?: ""
        BodyText("${p.label}$reached · ${formatCount(p.sentThisRun)} records sent", color = c.mute, style = Meta)
    }
    state.lastError?.let {
        BodyText("Last run ${formatWhen(state.lastRunAt).lowercase()}: $it", color = c.danger, style = Meta)
    }
    state.lastErrorTrace?.let { trace -> LastError(trace, state.lastErrorAt) }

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

/** The last error's stack trace, folded away, with Copy and Share to send it on. */
@Composable
private fun LastError(trace: String, at: String?) {
    val c = Vitals.colors
    val context = LocalContext.current
    var open by rememberSaveable { mutableStateOf(false) }
    VCard {
        LabelText("Last error")
        BodyText("${formatWhen(at)} · ${trace.lineSequence().first()}", color = c.mute, style = Meta)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            SecondaryButton(if (open) "Hide Trace" else "Show Trace", onClick = { open = !open })
            SecondaryButton("Copy", onClick = {
                val clipboard = context.getSystemService(ClipboardManager::class.java)
                clipboard.setPrimaryClip(ClipData.newPlainText("vitals error", trace))
            })
            SecondaryButton("Share", onClick = {
                val send = Intent(Intent.ACTION_SEND).setType("text/plain")
                    .putExtra(Intent.EXTRA_SUBJECT, "vitals sync error")
                    .putExtra(Intent.EXTRA_TEXT, trace)
                context.startActivity(Intent.createChooser(send, "Share the error"))
            })
        }
        if (open) {
            Text(
                trace,
                style = Meta.copy(fontFamily = FontFamily.Monospace, fontSize = 11.sp, lineHeight = 14.sp),
                color = c.fg,
                modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                softWrap = false,
            )
        }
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
