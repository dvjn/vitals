package dev.dvjn.vitals.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.UiState

/** The main page: where the sync stands, then the sources that feed the server. */
@Composable
fun HomeScreen(container: AppContainer, ui: UiState, onSettings: () -> Unit, onError: () -> Unit) {
    val snackbar = remember { SnackbarHostState() }
    val access = rememberAccess(container)
    Page(
        "Vitals",
        snackbar = snackbar,
        actions = { IconButton(onClick = onSettings, shape = MaterialTheme.shapes.small) { Icon(Icons.Filled.Settings, contentDescription = "Settings") } },
    ) {
        val a = access.access ?: return@Page
        Status(container, a, onError)
        SectionTitle("Sources")
        OutlinedCard {
            ListItem(
                modifier = Modifier.clickable(onClick = access.open),
                leadingContent = { Icon(Icons.Filled.Favorite, contentDescription = null) },
                supportingContent = { Text(if (a.missing.isEmpty()) "Allowed" else "Needs access") },
                trailingContent = { Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null) },
            ) { Text("Health Connect") }
            Connections(container, ui, snackbar)
        }
    }
}

/** The sync's state in a line, a line about it, and Sync now, which stays in place while a sync runs. */
@Composable
private fun Status(container: AppContainer, access: Access, onError: () -> Unit) {
    val state by container.syncState.state.collectAsState()
    val progress by container.sync.progress.collectAsState()
    val p = progress
    val failed = p == null && state.lastError != null
    val (headline, supporting) = when {
        p != null -> (if (p.week != null) "Syncing history" else "Syncing") to (p.week?.let { "Week of $it" } ?: "New records")
        access.allowed.isEmpty() -> "Not syncing" to "Allow access to Health Connect below."
        failed -> "Sync failed" to formatWhen(state.lastErrorAt ?: state.lastRunAt)
        access.allowed.any { state.kinds[it.kind]?.exhausted != true } ->
            "History not fully sent" to (state.historyThrough?.let { "Sent back to ${formatDay(it)}" } ?: "Starts with the next sync")
        else -> "Up to date" to "Synced ${formatWhenInline(state.lastSuccessAt)}"
    }
    OutlinedCard {
        ListItem(
            leadingContent = {
                when {
                    p != null -> CircularProgressIndicator(Modifier.size(24.dp))
                    failed || access.allowed.isEmpty() -> Icon(Icons.Filled.Warning, contentDescription = null)
                    else -> Icon(Icons.Filled.CheckCircle, contentDescription = null)
                }
            },
            supportingContent = { Text(supporting) },
        ) { Text(headline) }
        Row(Modifier.padding(start = 16.dp, end = 16.dp, bottom = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = container::syncNow, enabled = p == null && access.allowed.isNotEmpty(), shape = MaterialTheme.shapes.small) { Text("Sync now") }
            if (failed && state.lastErrorTrace != null) TextButton(onClick = onError, shape = MaterialTheme.shapes.small) { Text("Details") }
        }
    }
}
