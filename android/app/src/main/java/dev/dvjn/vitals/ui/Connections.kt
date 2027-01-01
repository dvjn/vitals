package dev.dvjn.vitals.ui

import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AccountCircle
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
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
import dev.dvjn.vitals.UiState
import dev.dvjn.vitals.api.Connection
import dev.dvjn.vitals.openInTab
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** The server's connections, a list item each, read on every return to the page, and again while one syncs. */
@Composable
fun Connections(container: AppContainer, ui: UiState, snackbar: SnackbarHostState) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var connections by remember { mutableStateOf<List<Connection>?>(null) }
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
    if (list == null) {
        if (failed) {
            ListItem(
                leadingContent = { Icon(Icons.Filled.Warning, contentDescription = null) },
                supportingContent = { Text("Couldn't reach the server") },
                trailingContent = { TextButton(onClick = { refresh++ }, shape = MaterialTheme.shapes.small) { Text("Retry") } },
            ) { Text("Connections") }
        }
        return
    }
    list.forEach { conn ->
        val relink = conn.status == "relink"
        ListItem(
            leadingContent = { Icon(Icons.Filled.AccountCircle, contentDescription = null) },
            supportingContent = {
                Text(
                    when {
                        !conn.connected -> "Not connected"
                        relink -> "Needs reconnecting"
                        conn.syncing -> "Syncing"
                        conn.status == "not_linked" -> "Waiting for ${conn.name}"
                        conn.lastError != null -> "Sync failed"
                        else -> "Connected"
                    },
                )
            },
            trailingContent = {
                if (!conn.connected || relink) {
                    FilledTonalButton(onClick = {
                        if (!openInTab(context, conn.linkUrl)) scope.launch { snackbar.showSnackbar("No browser is installed. Install one to connect.") }
                    }, shape = MaterialTheme.shapes.small) { Text("Connect") }
                }
            },
        ) { Text(conn.name) }
    }
}

private fun returnMessage(name: String, result: String): String = when (result) {
    "connected" -> "Connected $name. Its sync has started."
    "not_linked" -> "Connected, but $name hasn't set your account up for its API."
    "denied" -> "Access to $name was declined."
    else -> "Connecting $name failed. Try again."
}
