package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.material3.SnackbarHostState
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
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleResumeEffect
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.api.Connection
import dev.dvjn.vitals.openInTab
import dev.dvjn.vitals.ui.theme.Badge
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.SecondaryButton
import dev.dvjn.vitals.ui.theme.Strong
import dev.dvjn.vitals.ui.theme.Tone
import dev.dvjn.vitals.ui.theme.VCard
import dev.dvjn.vitals.ui.theme.Vitals
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * The server's connections, a card each: accounts at other services the server
 * syncs from. Read on every return to the screen, and again while one syncs.
 */
@Composable
fun Connections(container: AppContainer, ui: UiState, snackbar: SnackbarHostState) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val c = Vitals.colors
    var connections by remember { mutableStateOf<List<Connection>?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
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
    LaunchedEffect(connections) {
        if (connections?.any { it.syncing } == true) {
            delay(5_000)
            refresh++
        }
    }
    LaunchedEffect(returned, connections) {
        val r = returned ?: return@LaunchedEffect
        val list = connections ?: return@LaunchedEffect
        ui.connectionReturn.value = null
        snackbar.showSnackbar(returnMessage(list.firstOrNull { it.provider == r.provider }?.name ?: "The provider", r.result))
    }

    val list = connections
    when {
        list == null && error == null -> VCard { BodyText("Reading the server's connections…", color = c.mute, style = Meta) }
        list == null -> VCard {
            BodyText("The server's connections couldn't be read.", style = Strong)
            BodyText(error ?: "", color = c.danger, style = Meta)
            SecondaryButton("Try Again", onClick = { refresh++ })
        }
        else -> list.forEach { conn ->
            ConnectionCard(
                conn,
                onConnect = {
                    if (!openInTab(context, conn.linkUrl)) scope.launch { snackbar.showSnackbar("No browser is installed. Install one to connect.") }
                },
                onSync = {
                    scope.launch {
                        try {
                            container.api.syncConnection(conn.provider)
                            refresh++
                            snackbar.showSnackbar("${conn.name} sync queued.")
                        } catch (e: Exception) {
                            snackbar.showSnackbar(e.message ?: "The server couldn't be reached.")
                        }
                    }
                },
            )
        }
    }
}

@Composable
private fun ConnectionCard(conn: Connection, onConnect: () -> Unit, onSync: () -> Unit) {
    val c = Vitals.colors
    VCard {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                BodyText(conn.name, style = Strong)
                BodyText(
                    listOfNotNull("On the server", "last sync ${formatWhenInline(conn.lastSyncAt)}".takeIf { conn.connected })
                        .joinToString(" · "),
                    color = c.mute,
                    style = Meta,
                )
            }
            when {
                conn.syncing -> Badge("Syncing")
                conn.status == "connected" -> Badge("Connected")
                conn.status == "not_linked" -> Badge("Not set up", Tone.Danger)
                conn.status == "relink" -> Badge("Connect again", Tone.Danger)
                else -> Badge("Not connected", Tone.Quiet)
            }
        }
        if (conn.status == "not_linked") {
            BodyText("Connected, but ${conn.name} hasn't set your account up for its API. Each sync checks again.", color = c.mute, style = Meta)
        }
        conn.lastError?.let { BodyText(it, color = c.danger, style = Meta) }
        Spacer(Modifier.height(2.dp))
        when {
            conn.status != "connected" && !conn.connected -> SecondaryButton("Connect", onClick = onConnect)
            conn.status == "relink" -> SecondaryButton("Connect Again", onClick = onConnect)
            else -> Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                SecondaryButton(if (conn.syncing) "Syncing…" else "Sync Now", enabled = !conn.syncing, onClick = onSync)
                if (conn.status != "connected") SecondaryButton("Connect Again", onClick = onConnect)
            }
        }
    }
}

private fun returnMessage(name: String, result: String): String = when (result) {
    "connected" -> "Connected $name. Its sync has started."
    "not_linked" -> "Connected, but $name hasn't set your account up for its API."
    "denied" -> "Access to $name was declined."
    else -> "Connecting $name failed. Try again."
}
