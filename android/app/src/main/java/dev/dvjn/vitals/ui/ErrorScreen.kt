package dev.dvjn.vitals.ui

import android.content.Intent
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.Button
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.platform.LocalContext
import dev.dvjn.vitals.AppContainer

/** The last error the sync caught: what it was and its stack trace, to share or select. */
@Composable
fun ErrorScreen(container: AppContainer, onBack: () -> Unit) {
    val state by container.syncState.state.collectAsState()
    val context = LocalContext.current
    Page("Last error", onBack) {
        val trace = state.lastErrorTrace
        if (trace == null) {
            Text("The sync has caught no error.")
            return@Page
        }
        OutlinedCard {
            ListItem(
                supportingContent = { Text(formatWhen(state.lastErrorAt)) },
            ) { Text(state.lastError ?: trace.lineSequence().first()) }
        }
        Button(
            onClick = {
                val send = Intent(Intent.ACTION_SEND).setType("text/plain")
                    .putExtra(Intent.EXTRA_SUBJECT, "vitals sync error")
                    .putExtra(Intent.EXTRA_TEXT, trace)
                context.startActivity(Intent.createChooser(send, null))
            },
            shape = MaterialTheme.shapes.small,
        ) { Text("Share") }
        SelectionContainer { Text(trace, style = MaterialTheme.typography.bodySmall) }
    }
}
