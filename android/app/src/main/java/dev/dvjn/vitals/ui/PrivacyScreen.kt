package dev.dvjn.vitals.ui

import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

@Composable
fun PrivacyScreen(onClose: () -> Unit) {
    Screen("Your health data", onBack = onClose) {
        Text(
            "Vitals reads the Health Connect records you allow and sends them, as they are, to the vitals server you " +
                "signed in to, and to nothing else. The server keeps them under your account. The app keeps only " +
                "its session and how far it has synced.",
            Modifier.padding(horizontal = 16.dp),
        )
        Text(
            "It reads in the background only if you allow it, and reads history from before you first allowed " +
                "access only if you allow that too. Signing out revokes the app's access at the server.",
            Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
        )
    }
}
