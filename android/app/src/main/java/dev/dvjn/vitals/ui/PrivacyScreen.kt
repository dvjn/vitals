package dev.dvjn.vitals.ui

import androidx.compose.runtime.Composable
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.DisplayText

@Composable
fun PrivacyScreen(onClose: () -> Unit) {
    Screen("Privacy", onBack = onClose) {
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
    }
}
