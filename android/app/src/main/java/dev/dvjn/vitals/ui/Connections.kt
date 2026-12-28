package dev.dvjn.vitals.ui

import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.LifecycleResumeEffect
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.api.Connection
import dev.dvjn.vitals.openInTab
import dev.dvjn.vitals.ui.theme.StatusText
import dev.dvjn.vitals.ui.theme.Tone
import dev.dvjn.vitals.ui.theme.groupItemColors
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * The server's connections, a list item each: accounts at other services the
 * server syncs from, with their state and Connect. Shows [latest], read on every return to the
 * screen, and again while one syncs.
 */
@Composable
fun Connections(container: AppContainer, ui: UiState, snackbar: SnackbarHostState, latest: MutableState<List<Connection>?>) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var connections by latest
    var failed by remember { mutableStateOf(false) }
    var refresh by remember { mutableIntStateOf(0) }
    val returned by ui.connectionReturn.collectAsState()

    LifecycleResumeEffect(Unit) {
        refresh++
        onPauseOrDispose { }
    }
    LaunchedEffect(refresh) {
        if (refresh == 0) return@LaunchedEffect // resuming asks for the first read
        try {
            connections = container.api.connections()
            failed = false
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            failed = true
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
        list == null && !failed -> Unit
        list == null -> ListItem(
            colors = groupItemColors(),
            headlineContent = { Text("Connections") },
            supportingContent = { StatusText("Couldn't reach the server", Tone.Bad) },
            trailingContent = { TextButton(onClick = { refresh++ }) { Text("Retry") } },
        )
        else -> list.forEach { conn ->
            ConnectionItem(conn) {
                if (!openInTab(context, conn.linkUrl)) scope.launch { snackbar.showSnackbar("No browser is installed. Install one to connect.") }
            }
        }
    }
}

/** A connection: its state in a word, and Connect while it isn't linked. */
@Composable
private fun ConnectionItem(conn: Connection, onConnect: () -> Unit) {
    val relink = conn.status == "relink"
    ListItem(
        colors = groupItemColors(),
        headlineContent = { Text(conn.name) },
        supportingContent = {
            when {
                !conn.connected -> StatusText("Not connected", Tone.Neutral)
                relink -> StatusText("Needs reconnecting", Tone.Bad)
                conn.syncing -> StatusText("Syncing", Tone.Neutral)
                conn.status == "not_linked" -> StatusText("Waiting for ${conn.name}", Tone.Neutral)
                conn.lastError != null -> StatusText("Sync failed", Tone.Bad)
                else -> StatusText("Connected", Tone.Good)
            }
        },
        trailingContent = {
            if (!conn.connected || relink) FilledTonalButton(onClick = onConnect) { Text("Connect") }
        },
    )
}

private fun returnMessage(name: String, result: String): String = when (result) {
    "connected" -> "Connected $name. Its sync has started."
    "not_linked" -> "Connected, but $name hasn't set your account up for its API."
    "denied" -> "Access to $name was declined."
    else -> "Connecting $name failed. Try again."
}
