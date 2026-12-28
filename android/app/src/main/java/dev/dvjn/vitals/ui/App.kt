package dev.dvjn.vitals.ui

import androidx.compose.animation.AnimatedContentTransitionScope.SlideDirection
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LargeTopAppBar
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.api.Connection
import dev.dvjn.vitals.auth.AuthState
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
    Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        when (val a = auth) {
            is AuthState.SignedOut -> SignInScreen(container, ui, a.message)
            is AuthState.SignedIn -> key(a.serverUrl) { SignedIn(container, ui, a.serverUrl) }
        }
    }
}

/**
 * One main screen, the sync and its sources, with the rest a step behind it:
 * Settings, Health Connect's permissions and the last error.
 */
@Composable
private fun SignedIn(container: AppContainer, ui: UiState, serverUrl: String) {
    val nav = rememberNavController()
    val snackbar = remember { SnackbarHostState() }
    val access = rememberAccess(container)
    // One step back, and only from the screen on top, so a second tap during the transition doesn't pop Home.
    val back: () -> Unit = {
        if (nav.currentBackStackEntry?.lifecycle?.currentState == Lifecycle.State.RESUMED) nav.popBackStack()
    }
    fun open(route: String) = nav.navigate(route) { launchSingleTop = true }

    // Kept here so Home comes back with its list in place instead of growing it in again.
    val connections = remember { mutableStateOf<List<Connection>?>(null) }

    // The back gesture plays its transition by progress, so only a linear one keeps up with the finger.
    val drag = tween<IntOffset>(easing = LinearEasing)
    NavHost(
        navController = nav,
        startDestination = Route.HOME,
        enterTransition = { slideIntoContainer(SlideDirection.Start) },
        exitTransition = { slideOutOfContainer(SlideDirection.Start) },
        popEnterTransition = { slideIntoContainer(SlideDirection.End) },
        popExitTransition = { slideOutOfContainer(SlideDirection.End) },
        predictivePopEnterTransition = { slideIntoContainer(SlideDirection.End, drag) },
        predictivePopExitTransition = { slideOutOfContainer(SlideDirection.End, drag) },
    ) {
        composable(Route.HOME) {
            HomeScreen(
                container, ui, access, snackbar, connections,
                onHealth = { open(Route.HEALTH) },
                onError = { open(Route.ERROR) },
                onSettings = { open(Route.SETTINGS) },
            )
        }
        composable(Route.HEALTH) { HealthScreen(access, back) }
        composable(Route.ERROR) { ErrorScreen(container, back) }
        composable(Route.SETTINGS) {
            SettingsScreen(container, access, serverUrl, back, onHealth = { open(Route.HEALTH) }, onError = { open(Route.ERROR) })
        }
    }
}

/**
 * A screen's frame: a large top app bar that collapses as its content
 * scrolls, the content under it and behind the navigation bar.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun Screen(
    title: @Composable () -> Unit,
    onBack: (() -> Unit)? = null,
    snackbar: SnackbarHostState? = null,
    actions: @Composable RowScope.() -> Unit = {},
    content: @Composable ColumnScope.() -> Unit,
) {
    val behavior = TopAppBarDefaults.exitUntilCollapsedScrollBehavior()
    Scaffold(
        modifier = Modifier.nestedScroll(behavior.nestedScrollConnection),
        topBar = {
            LargeTopAppBar(
                title = title,
                navigationIcon = {
                    if (onBack != null) {
                        IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back") }
                    }
                },
                actions = actions,
                scrollBehavior = behavior,
            )
        },
        snackbarHost = { if (snackbar != null) SnackbarHost(snackbar) },
    ) { inner ->
        Column(
            Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(inner)
                .padding(start = 16.dp, end = 16.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
            content = content,
        )
    }
}

@Composable
fun Screen(
    title: String,
    onBack: (() -> Unit)? = null,
    snackbar: SnackbarHostState? = null,
    actions: @Composable RowScope.() -> Unit = {},
    content: @Composable ColumnScope.() -> Unit,
) = Screen({ Text(title) }, onBack, snackbar, actions, content)
