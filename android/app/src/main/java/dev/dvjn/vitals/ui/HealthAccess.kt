package dev.dvjn.vitals.ui

import android.Manifest
import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.core.net.toUri
import androidx.health.connect.client.HealthConnectClient
import androidx.health.connect.client.HealthConnectFeatures
import androidx.health.connect.client.PermissionController
import androidx.lifecycle.compose.LifecycleResumeEffect
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.health.BACKGROUND_PERMISSION
import dev.dvjn.vitals.health.HISTORY_PERMISSION
import dev.dvjn.vitals.health.RECORD_TYPES
import dev.dvjn.vitals.health.RecordType

private const val PROVIDER = "com.google.android.apps.healthdata"

/** What Health Connect offers on this phone and what the app may read. */
data class Access(
    val sdk: Int,
    val granted: Set<String> = emptySet(),
    val wanted: Set<String> = emptySet(),
    val unsupported: Set<String> = emptySet(),
) {
    val available: Boolean get() = sdk == HealthConnectClient.SDK_AVAILABLE
    val missing: Set<String> get() = wanted - granted

    /** The record types this phone's Health Connect has, and those of them the app may read. */
    val types: List<RecordType> get() = RECORD_TYPES.filter { it.kind !in unsupported }
    val allowed: List<RecordType> get() = types.filter { it.readPermission in granted }

    val history: Boolean get() = HISTORY_PERMISSION in granted
    val background: Boolean get() = BACKGROUND_PERMISSION in granted

    /** Background reads are allowed, or this Health Connect asks no permission for them. */
    val backgroundOk: Boolean get() = background || BACKGROUND_PERMISSION !in wanted
}

private suspend fun readAccess(context: Context): Access {
    val sdk = HealthConnectClient.getSdkStatus(context)
    if (sdk != HealthConnectClient.SDK_AVAILABLE) return Access(sdk)
    val client = HealthConnectClient.getOrCreate(context)
    fun available(feature: Int) =
        client.features.getFeatureStatus(feature) == HealthConnectFeatures.FEATURE_STATUS_AVAILABLE
    val unsupported = RECORD_TYPES.filter { it.feature != null && !available(it.feature) }.map { it.kind }.toSet()
    val wanted = buildSet {
        RECORD_TYPES.filter { it.kind !in unsupported }.forEach { add(it.readPermission) }
        if (available(HealthConnectFeatures.FEATURE_READ_HEALTH_DATA_HISTORY)) add(HISTORY_PERMISSION)
        if (available(HealthConnectFeatures.FEATURE_READ_HEALTH_DATA_IN_BACKGROUND)) add(BACKGROUND_PERMISSION)
    }
    return Access(sdk, client.permissionController.getGrantedPermissions(), wanted, unsupported)
}

/** The app's Health Connect access as the screens see it, and how they ask for more. */
@Stable
class AccessState(
    /** Null until it has been read. */
    val access: Access?,
    /** Whether the person has been asked during this visit; after two refusals Health Connect stops asking. */
    val asked: Boolean,
    val request: () -> Unit,
)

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
    // Before the first ask, on Android 13 and newer: may the app show notifications, where a long sync shows its progress?
    val notifications = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {
        access?.let { launcher.launch(it.wanted) }
    }
    return AccessState(access, asked) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && !container.askedNotifications) {
            container.askedNotifications = true
            notifications.launch(Manifest.permission.POST_NOTIFICATIONS)
        } else {
            access?.let { launcher.launch(it.wanted) }
        }
    }
}

fun openHealthConnect(context: Context) {
    runCatching { context.startActivity(Intent(HealthConnectClient.ACTION_HEALTH_CONNECT_SETTINGS)) }
}

fun openHealthConnectStore(context: Context) {
    val uri = "market://details?id=$PROVIDER&url=healthconnect%3A%2F%2Fonboarding".toUri()
    runCatching {
        context.startActivity(Intent(Intent.ACTION_VIEW, uri).setPackage("com.android.vending").putExtra("overlay", true))
    }.onFailure {
        runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, "https://play.google.com/store/apps/details?id=$PROVIDER".toUri())) }
    }
}
