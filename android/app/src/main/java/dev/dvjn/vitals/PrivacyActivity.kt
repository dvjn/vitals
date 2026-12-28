package dev.dvjn.vitals

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import dev.dvjn.vitals.ui.PrivacyScreen
import dev.dvjn.vitals.ui.theme.VitalsTheme

/** Why the app reads health data, shown from Health Connect's permission screens. */
class PrivacyActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent { VitalsTheme { PrivacyScreen(onClose = ::finish) } }
    }
}
