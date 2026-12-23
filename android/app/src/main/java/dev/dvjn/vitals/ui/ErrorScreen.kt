package dev.dvjn.vitals.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.os.Build
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.LabelText
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.SecondaryButton
import dev.dvjn.vitals.ui.theme.SectionLabel
import dev.dvjn.vitals.ui.theme.VCard
import dev.dvjn.vitals.ui.theme.Vitals
import kotlinx.coroutines.launch

/** The last error the sync caught: what it was and its stack trace, to copy or share. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ErrorScreen(container: AppContainer, snackbar: SnackbarHostState, onBack: () -> Unit) {
    val state by container.syncState.state.collectAsState()
    val context = LocalContext.current
    val haptics = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()
    val c = Vitals.colors
    Screen("Last error", onBack) {
        val trace = state.lastErrorTrace
        if (trace == null) {
            BodyText("The sync has caught no error.", color = c.mute)
            return@Screen
        }
        VCard {
            LabelText(formatWhen(state.lastErrorAt), color = c.danger)
            BodyText(state.lastError ?: trace.lineSequence().first())
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            SecondaryButton("Copy", onClick = {
                context.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("vitals error", trace))
                haptics.performHapticFeedback(HapticFeedbackType.Confirm)
                // Android 13 and newer show their own note that something was copied.
                if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) scope.launch { snackbar.showSnackbar("Copied.") }
            })
            SecondaryButton("Share", onClick = {
                val send = Intent(Intent.ACTION_SEND).setType("text/plain")
                    .putExtra(Intent.EXTRA_SUBJECT, "vitals sync error")
                    .putExtra(Intent.EXTRA_TEXT, trace)
                context.startActivity(Intent.createChooser(send, "Share the error"))
            })
        }
        SectionLabel("Stack trace")
        VCard {
            Text(
                trace,
                style = Meta.copy(fontFamily = FontFamily.Monospace, fontSize = 11.sp, lineHeight = 15.sp),
                color = c.fg,
                modifier = Modifier.horizontalScroll(rememberScrollState()),
                softWrap = false,
            )
        }
    }
}
