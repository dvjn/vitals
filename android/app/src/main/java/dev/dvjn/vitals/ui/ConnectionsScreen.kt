package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleResumeEffect
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.api.Connection
import dev.dvjn.vitals.openInTab
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.DisplayText
import dev.dvjn.vitals.ui.theme.FieldRow
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.PrimaryButton
import dev.dvjn.vitals.ui.theme.SecondaryButton
import dev.dvjn.vitals.ui.theme.VCard
import dev.dvjn.vitals.ui.theme.Vitals
import kotlinx.coroutines.launch

@Composable
fun ConnectionsScreen(container: AppContainer, ui: UiState) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val c = Vitals.colors
    var connections by remember { mutableStateOf<List<Connection>?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var notice by remember { mutableStateOf<String?>(null) }
    var refresh by remember { mutableIntStateOf(0) }
    val returned by ui.connectionReturn.collectAsState()

    LifecycleResumeEffect(Unit) {
        refresh++
        onPauseOrDispose { }
    }
    LaunchedEffect(refresh) {
        try {
            connections = container.api.connections()
            error = null
        } catch (e: Exception) {
            error = e.message ?: "The server couldn't be reached."
        }
    }

    BodyText(
        "Accounts at other services the server syncs from. Connecting opens your server in a browser tab.",
        color = c.mute,
        style = Meta,
    )
    returned?.let { r ->
        val name = connections?.firstOrNull { it.provider == r.provider }?.name ?: "The provider"
        VCard(accent = true) {
            BodyText(returnMessage(name, r.result), color = c.onAccent)
            SecondaryButton("Dismiss", onClick = { ui.connectionReturn.value = null })
        }
    }
    notice?.let { BodyText(it, color = c.accentText) }
    error?.let { BodyText(it, color = c.danger) }

    val list = connections
    when {
        list == null && error == null -> BodyText("Loading…", color = c.mute)
        list != null && list.isEmpty() -> VCard {
            BodyText("The server offers no connections. Its admin sets them up.", color = c.mute)
        }
        list != null -> list.forEach { conn ->
            VCard {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    DisplayText(conn.name, size = 24)
                }
                FieldRow("Status", statusOf(conn), if (conn.status == "connected") c.fg else c.mute)
                if (conn.connected) FieldRow("Last sync", formatWhen(conn.lastSyncAt))
                conn.lastError?.let { BodyText(it, color = c.danger, style = Meta) }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                    if (conn.status != "connected") {
                        PrimaryButton(if (conn.connected) "Connect Again" else "Connect", onClick = {
                            if (!openInTab(context, conn.linkUrl)) error = "No browser is installed. Install one to connect."
                        })
                    }
                    if (conn.connected && conn.status != "relink") {
                        SecondaryButton("Sync Now", enabled = !conn.syncing, onClick = {
                            scope.launch {
                                try {
                                    container.api.syncConnection(conn.provider)
                                    notice = "${conn.name} sync queued."
                                    refresh++
                                } catch (e: Exception) {
                                    error = e.message
                                }
                            }
                        })
                    }
                }
            }
        }
    }
    SecondaryButton("Refresh", onClick = { refresh++ })
}

private fun returnMessage(name: String, result: String): String = when (result) {
    "connected" -> "Connected $name. Its sync has started."
    "not_linked" -> "Connected, but $name hasn't set your account up for its API. Each sync checks again."
    "denied" -> "Access to $name was declined."
    else -> "Connecting $name failed. Try again."
}

private fun statusOf(conn: Connection): String = when {
    conn.syncing -> "Syncing"
    conn.status == "connected" -> "Connected"
    conn.status == "not_linked" -> "Not set up at the provider"
    conn.status == "relink" -> "Connect again"
    else -> "Not connected"
}

