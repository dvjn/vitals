package dev.dvjn.vitals.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.auth.AuthState
import dev.dvjn.vitals.ui.theme.LabelText
import dev.dvjn.vitals.ui.theme.Mark
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.DisplayText
import dev.dvjn.vitals.ui.theme.Vitals
import kotlinx.coroutines.flow.MutableStateFlow

enum class Tab(val title: String) { Status("Status"), Health("Health"), Connections("Connections"), Settings("Settings") }

/** Where linking a provider in the Custom Tab ended: `dev.dvjn.vitals:/connections?provider=&result=`. */
data class ConnectionReturn(val provider: String, val result: String)

/** What the screens share with the activity: the tab, and what came back through redirects. */
class UiState {
    val tab = MutableStateFlow(Tab.Status)
    val signingIn = MutableStateFlow(false)
    val signInError = MutableStateFlow<String?>(null)
    val connectionReturn = MutableStateFlow<ConnectionReturn?>(null)
}

@Composable
fun App(container: AppContainer, ui: UiState) {
    val auth by container.auth.state.collectAsState()
    Box(
        Modifier
            .fillMaxSize()
            .background(Vitals.colors.bg)
            .safeDrawingPadding(),
    ) {
        when (val a = auth) {
            is AuthState.SignedOut -> SignInScreen(container, ui, a.message)
            is AuthState.SignedIn -> SignedIn(container, ui, a.serverUrl)
        }
    }
}

@Composable
private fun SignedIn(container: AppContainer, ui: UiState, serverUrl: String) {
    val tab by ui.tab.collectAsState()
    Column(Modifier.fillMaxSize()) {
        Row(
            Modifier
                .fillMaxWidth()
                .height(56.dp)
                .padding(horizontal = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Mark(size = 24.dp)
            Spacer(Modifier.width(10.dp))
            DisplayText("Vitals", size = 22)
            Spacer(Modifier.weight(1f))
            BodyText(serverUrl.substringAfter("://"), color = Vitals.colors.mute, style = Meta)
        }
        Row(
            Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = 8.dp),
        ) {
            Tab.entries.forEach { t -> TabItem(t.title, t == tab) { ui.tab.value = t } }
        }
        Column(
            Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            DisplayText(tab.title, size = 34)
            Spacer(Modifier.height(4.dp))
            when (tab) {
                Tab.Status -> StatusScreen(container)
                Tab.Health -> HealthScreen(container)
                Tab.Connections -> ConnectionsScreen(container, ui)
                Tab.Settings -> SettingsScreen(container, serverUrl)
            }
        }
    }
}

@Composable
private fun TabItem(title: String, selected: Boolean, onClick: () -> Unit) {
    val c = Vitals.colors
    Column(
        Modifier
            .width(IntrinsicSize.Max)
            .clickable(role = Role.Tab, onClick = onClick)
            .padding(horizontal = 8.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        LabelText(title, Modifier.padding(vertical = 10.dp), color = if (selected) c.fg else c.mute)
        Box(
            Modifier
                .height(2.dp)
                .fillMaxWidth()
                .background(if (selected) c.accent else c.bg),
        ) {}
    }
}
