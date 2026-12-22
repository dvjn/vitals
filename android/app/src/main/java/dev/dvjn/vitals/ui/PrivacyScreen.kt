package dev.dvjn.vitals.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.DisplayText
import dev.dvjn.vitals.ui.theme.Mark
import dev.dvjn.vitals.ui.theme.SecondaryButton
import dev.dvjn.vitals.ui.theme.Vitals

@Composable
fun PrivacyScreen(onClose: () -> Unit) {
    Column(
        Modifier
            .fillMaxSize()
            .background(Vitals.colors.bg)
            .safeDrawingPadding()
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Mark(size = 40.dp)
        DisplayText("Your health data", size = 34)
        BodyText(
            "Vitals reads the Health Connect records you allow and sends them, as they are, to the vitals server you " +
                "signed in to, and to nothing else. The server keeps them under your account. The app keeps only " +
                "its session and how far it has synced.",
        )
        BodyText(
            "It reads in the background only if you allow it, and reads history from before you first allowed " +
                "access only if you allow that too. Signing out revokes the app's access at the server.",
        )
        SecondaryButton("Close", onClick = onClose)
    }
}
