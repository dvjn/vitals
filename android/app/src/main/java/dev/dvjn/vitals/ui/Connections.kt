package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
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
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleResumeEffect
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.api.Connection
import dev.dvjn.vitals.openInTab
import dev.dvjn.vitals.ui.theme.groupItemColors
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * The server's connections, a list item each: accounts at other services the
 * server syncs from. Read on every return to the screen, and again while one
 * syncs.
 */
@Composable
fun Connections(container: AppContainer, ui: UiState, snackbar: SnackbarHostState) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val scheme = MaterialTheme.colorScheme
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
        list == null && error == null -> Unit
        list == null -> ListItem(
            colors = groupItemColors(),
            headlineContent = { Text("The server's connections couldn't be read") },
            supportingContent = { Text(error ?: "", color = scheme.error) },
            trailingContent = { TextButton(onClick = { refresh++ }) { Text("Retry", color = scheme.onSurface) } },
        )
        else -> list.forEach { conn ->
            ConnectionItem(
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
private fun ConnectionItem(conn: Connection, onConnect: () -> Unit, onSync: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    val linked = conn.connected && conn.status != "relink"
    ListItem(
        colors = groupItemColors(),
        headlineContent = { Text(conn.name) },
        supportingContent = {
            Column {
                Text(
                    listOfNotNull(
                        "On the server",
                        when {
                            conn.syncing -> "syncing"
                            conn.status == "connected" -> "connected"
                            conn.status == "not_linked" -> "not set up at ${conn.name}"
                            conn.status == "relink" -> "connect it again"
                            else -> "not connected"
                        },
                        "last sync ${formatWhenInline(conn.lastSyncAt)}".takeIf { conn.connected && conn.lastSyncAt != null },
                    ).joinToString(" · "),
                )
                if (conn.status == "not_linked") Text("Its API hasn't set your account up. Each sync checks again.")
                conn.lastError?.let { Text(it, Modifier.padding(top = 2.dp), color = scheme.error) }
            }
        },
        trailingContent = {
            if (linked) {
                FilledTonalButton(onClick = onSync, enabled = !conn.syncing) { Text("Sync now") }
            } else {
                OutlinedButton(onClick = onConnect) { Text(if (conn.connected) "Reconnect" else "Connect", color = scheme.onSurface) }
            }
        },
    )
}

private fun returnMessage(name: String, result: String): String = when (result) {
    "connected" -> "Connected $name. Its sync has started."
    "not_linked" -> "Connected, but $name hasn't set your account up for its API."
    "denied" -> "Access to $name was declined."
    else -> "Connecting $name failed. Try again."
}
