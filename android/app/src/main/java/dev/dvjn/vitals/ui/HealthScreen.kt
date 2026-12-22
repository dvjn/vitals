package dev.dvjn.vitals.ui

import android.content.Context
import android.content.Intent
import androidx.core.net.toUri
import androidx.activity.compose.rememberLauncherForActivityResult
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
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.FieldRow
import dev.dvjn.vitals.ui.theme.LabelText
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.PrimaryButton
import dev.dvjn.vitals.ui.theme.SecondaryButton
import dev.dvjn.vitals.ui.theme.VCard
import dev.dvjn.vitals.ui.theme.Vitals
import kotlinx.coroutines.launch

private const val PROVIDER = "com.google.android.apps.healthdata"

/** What Health Connect offers on this phone and what the app may read. */
private data class Access(
    val sdk: Int,
    val granted: Set<String> = emptySet(),
    val wanted: Set<String> = emptySet(),
    val unsupported: Set<String> = emptySet(),
)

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

@Composable
fun HealthScreen(container: AppContainer) {
    val context = LocalContext.current
    val c = Vitals.colors
    var access by remember { mutableStateOf<Access?>(null) }
    var refresh by remember { mutableIntStateOf(0) }
    var asked by remember { mutableStateOf(false) }

    LifecycleResumeEffect(Unit) {
        refresh++
        onPauseOrDispose { }
    }
    LaunchedEffect(refresh) { access = readAccess(context) }

    val request = rememberLauncherForActivityResult(PermissionController.createRequestPermissionResultContract()) { granted ->
        asked = true
        refresh++
        if (granted.isNotEmpty()) container.scope.launch { container.sync.run(background = false) }
    }

    val a = access ?: return
    when (a.sdk) {
        HealthConnectClient.SDK_UNAVAILABLE -> VCard {
            LabelText("Health Connect")
            BodyText("Health Connect isn't on this phone. Install it, then come back.")
            PrimaryButton("Get Health Connect", onClick = { openStore(context) })
        }
        HealthConnectClient.SDK_UNAVAILABLE_PROVIDER_UPDATE_REQUIRED -> VCard {
            LabelText("Health Connect")
            BodyText("Health Connect needs an update before the app can read from it.")
            PrimaryButton("Update Health Connect", onClick = { openStore(context) })
        }
        else -> {
            val missing = a.wanted - a.granted
            VCard(accent = missing.isEmpty()) {
                val types = RECORD_TYPES.count { it.readPermission in a.granted }
                val color = if (missing.isEmpty()) c.onAccent else c.fg
                LabelText("Access", color = if (missing.isEmpty()) c.onAccent else c.mute)
                BodyText("$types of ${RECORD_TYPES.size - a.unsupported.size} record types allowed", color = color)
                BodyText(
                    if (HISTORY_PERMISSION in a.granted) "History: all of it" else "History: the 30 days before access was first allowed",
                    color = color,
                )
                BodyText(
                    if (BACKGROUND_PERMISSION in a.granted) "Background sync: allowed" else "Background sync: not allowed, so it syncs only while open",
                    color = color,
                )
            }
            if (missing.isNotEmpty()) {
                PrimaryButton("Allow Access", onClick = { request.launch(a.wanted) })
                if (asked) {
                    BodyText(
                        "Some access is still off. After two refusals Health Connect stops asking; turn it on in Health Connect instead.",
                        color = c.danger,
                        style = Meta,
                    )
                }
            }
            SecondaryButton("Open Health Connect", onClick = {
                context.startActivity(Intent(HealthConnectClient.ACTION_HEALTH_CONNECT_SETTINGS))
            })
            VCard {
                LabelText("Record types")
                RECORD_TYPES.forEach { t ->
                    val status = when {
                        t.kind in a.unsupported -> "Not on this phone"
                        t.readPermission in a.granted -> "Allowed"
                        else -> "Off"
                    }
                    FieldRow(t.label, status, if (status == "Allowed") c.fg else c.mute)
                }
            }
        }
    }
}

private fun openStore(context: Context) {
    val uri = "market://details?id=$PROVIDER&url=healthconnect%3A%2F%2Fonboarding".toUri()
    runCatching {
        context.startActivity(Intent(Intent.ACTION_VIEW, uri).setPackage("com.android.vending").putExtra("overlay", true))
    }.onFailure {
        runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, "https://play.google.com/store/apps/details?id=$PROVIDER".toUri())) }
    }
}

