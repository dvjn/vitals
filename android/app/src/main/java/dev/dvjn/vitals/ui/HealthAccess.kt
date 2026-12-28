package dev.dvjn.vitals.ui

import android.Manifest
import android.content.Context
import android.content.Intent
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.health.connect.client.HealthConnectClient
import androidx.health.connect.client.HealthConnectFeatures
import androidx.health.connect.client.PermissionController
import androidx.lifecycle.compose.LifecycleResumeEffect
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.health.BACKGROUND_PERMISSION
import dev.dvjn.vitals.health.HISTORY_PERMISSION
import dev.dvjn.vitals.health.RECORD_TYPES
import dev.dvjn.vitals.health.RecordType

/** What the app may read from Health Connect, of all it wants to. */
data class Access(val granted: Set<String>, val wanted: Set<String>) {
    val missing: Set<String> get() = wanted - granted
    val allowed: List<RecordType> get() = RECORD_TYPES.filter { it.readPermission in granted }
}

private suspend fun readAccess(context: Context): Access {
    val client = HealthConnectClient.getOrCreate(context)
    fun available(feature: Int) =
        client.features.getFeatureStatus(feature) == HealthConnectFeatures.FEATURE_STATUS_AVAILABLE
    val wanted = buildSet {
        RECORD_TYPES.filter { it.feature == null || available(it.feature) }.forEach { add(it.readPermission) }
        if (available(HealthConnectFeatures.FEATURE_READ_HEALTH_DATA_HISTORY)) add(HISTORY_PERMISSION)
        if (available(HealthConnectFeatures.FEATURE_READ_HEALTH_DATA_IN_BACKGROUND)) add(BACKGROUND_PERMISSION)
    }
    return Access(client.permissionController.getGrantedPermissions(), wanted)
}

/** The app's Health Connect access, null until it has been read, and [open], which asks for what's missing or opens Health Connect. */
class AccessState(val access: Access?, val open: () -> Unit)

/** Reads the access on every return to the app, and syncs once more is granted. */
@Composable
fun rememberAccess(container: AppContainer): AccessState {
    val context = LocalContext.current
    var access by remember { mutableStateOf<Access?>(null) }
    var refresh by remember { mutableIntStateOf(0) }
    var asked by remember { mutableStateOf(false) }

    LifecycleResumeEffect(Unit) {
        refresh++
        onPauseOrDispose { }
    }
    LaunchedEffect(refresh) { access = runCatching { readAccess(context) }.getOrDefault(access) }

    val launcher = rememberLauncherForActivityResult(PermissionController.createRequestPermissionResultContract()) { granted ->
        asked = true
        refresh++
        if (granted.isNotEmpty()) container.syncNow()
    }
    // Before the first ask: may the app show notifications, where a long sync shows its progress?
    val notifications = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {
        access?.let { launcher.launch(it.wanted) }
    }
    return AccessState(access) {
        val a = access
        when {
            // After two refusals Health Connect stops asking; the rest is then allowed in its own settings.
            a == null || a.missing.isEmpty() || asked ->
                runCatching { context.startActivity(Intent(HealthConnectClient.ACTION_HEALTH_CONNECT_SETTINGS)) }
            !container.askedNotifications -> {
                container.askedNotifications = true
                notifications.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
            else -> launcher.launch(a.wanted)
        }
    }
}
