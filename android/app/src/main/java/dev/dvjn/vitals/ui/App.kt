package dev.dvjn.vitals.ui

import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.auth.AuthState
import dev.dvjn.vitals.ui.theme.ControlShape
import dev.dvjn.vitals.ui.theme.TopBar
import dev.dvjn.vitals.ui.theme.Vitals
import kotlinx.coroutines.flow.MutableStateFlow

/** Where linking a provider in the Custom Tab ended: `dev.dvjn.vitals:/connections?provider=&result=`. */
data class ConnectionReturn(val provider: String, val result: String)

/** What the screens share with the activity: what came back through redirects. */
class UiState {
    val signingIn = MutableStateFlow(false)
    val signInError = MutableStateFlow<String?>(null)
    val connectionReturn = MutableStateFlow<ConnectionReturn?>(null)
}

/** The screens behind the main one; each opens over it and the system back gesture closes it. */
private object Route {
    const val HOME = "home"
    const val HEALTH = "health"
    const val ERROR = "error"
    const val SETTINGS = "settings"
}

@Composable
fun App(container: AppContainer, ui: UiState) {
    val auth by container.auth.state.collectAsState()
    Box(Modifier.fillMaxSize().background(Vitals.colors.bg)) {
        when (val a = auth) {
            is AuthState.SignedOut -> SignInScreen(container, ui, a.message)
            is AuthState.SignedIn -> key(a.serverUrl) { SignedIn(container, ui, a.serverUrl) }
        }
    }
}

/**
 * One main screen, the sync and its sources, with the rest a step behind it:
 * Health Connect's access, the last error and Settings.
 */
@Composable
private fun SignedIn(container: AppContainer, ui: UiState, serverUrl: String) {
    val nav = rememberNavController()
    val snackbar = remember { SnackbarHostState() }
    val access = rememberAccess(container)
    val back: () -> Unit = { nav.popBackStack(Route.HOME, inclusive = false) }
    fun open(route: String) = nav.navigate(route) { launchSingleTop = true }
    val spec = tween<Float>(220)

    Box(Modifier.fillMaxSize()) {
        NavHost(
            navController = nav,
            startDestination = Route.HOME,
            enterTransition = { slideInHorizontally(tween(220)) { it / 6 } + fadeIn(spec) },
            exitTransition = { fadeOut(spec) },
            popEnterTransition = { fadeIn(spec) },
            popExitTransition = { slideOutHorizontally(tween(220)) { it / 6 } + fadeOut(spec) },
        ) {
            composable(Route.HOME) {
                HomeScreen(
                    container, ui, access, snackbar, serverUrl,
                    onHealth = { open(Route.HEALTH) },
                    onError = { open(Route.ERROR) },
                    onSettings = { open(Route.SETTINGS) },
                )
            }
            composable(Route.HEALTH) { HealthScreen(access, back) }
            composable(Route.ERROR) { ErrorScreen(container, snackbar, back) }
            composable(Route.SETTINGS) { SettingsScreen(container, serverUrl, back) }
        }
        SnackbarHost(
            snackbar,
            Modifier
                .align(Alignment.BottomCenter)
                .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Bottom + WindowInsetsSides.Horizontal)),
        ) { data ->
            Snackbar(data, shape = ControlShape, containerColor = Vitals.colors.fg, contentColor = Vitals.colors.bg)
        }
    }
}

/**
 * A screen's frame: the top bar, then its content scrolling under the
 * navigation bar, kept to a readable width on wide screens.
 */
@Composable
fun Screen(
    title: String?,
    onBack: (() -> Unit)? = null,
    actions: @Composable RowScope.() -> Unit = {},
    content: @Composable ColumnScope.() -> Unit,
) {
    Column(Modifier.fillMaxSize().background(Vitals.colors.bg)) {
        TopBar(title, onBack, actions)
        Box(
            Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal)),
            contentAlignment = Alignment.TopCenter,
        ) {
            Column(
                Modifier
                    .widthIn(max = 600.dp)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(start = 16.dp, top = 16.dp, end = 16.dp, bottom = 24.dp)
                    .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Bottom)),
                verticalArrangement = Arrangement.spacedBy(12.dp),
                content = content,
            )
        }
    }
}
