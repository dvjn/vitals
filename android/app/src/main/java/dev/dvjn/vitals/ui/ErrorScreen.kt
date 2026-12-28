package dev.dvjn.vitals.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.os.Build
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.TextButton
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.ui.theme.GroupCard
import dev.dvjn.vitals.ui.theme.SectionTitle
import dev.dvjn.vitals.ui.theme.groupItemColors
import kotlinx.coroutines.launch

/** The last error the sync caught: what it was and its stack trace, to copy or share. */
@Composable
fun ErrorScreen(container: AppContainer, onBack: () -> Unit) {
    val state by container.syncState.state.collectAsState()
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val snackbar = remember { SnackbarHostState() }
    val scheme = MaterialTheme.colorScheme
    Screen("Last error", onBack, snackbar) {
        val trace = state.lastErrorTrace
        if (trace == null) {
            Text("The sync has caught no error.", Modifier.padding(horizontal = 16.dp), color = scheme.onSurfaceVariant)
            return@Screen
        }
        GroupCard {
            ListItem(
                colors = groupItemColors(),
                overlineContent = { Text(formatWhen(state.lastErrorAt)) },
                headlineContent = { Text(state.lastError ?: trace.lineSequence().first()) },
            )
        }
        Row(Modifier.padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            FilledTonalButton(onClick = {
                context.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("vitals error", trace))
                // Android 13 and newer show their own note that something was copied.
                if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) scope.launch { snackbar.showSnackbar("Copied.") }
            }) { Text("Copy") }
            TextButton(onClick = {
                val send = Intent(Intent.ACTION_SEND).setType("text/plain")
                    .putExtra(Intent.EXTRA_SUBJECT, "vitals sync error")
                    .putExtra(Intent.EXTRA_TEXT, trace)
                context.startActivity(Intent.createChooser(send, "Share the error"))
            }) { Text("Share") }
        }
        SectionTitle("Stack trace")
        GroupCard {
            Text(
                trace,
                Modifier.horizontalScroll(rememberScrollState()).padding(16.dp),
                style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
                softWrap = false,
            )
        }
    }
}
