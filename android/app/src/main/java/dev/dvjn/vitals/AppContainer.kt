package dev.dvjn.vitals

import android.app.ActivityManager
import android.content.Context
import android.os.Build
import androidx.core.content.edit
import dev.dvjn.vitals.api.VitalsApi
import dev.dvjn.vitals.auth.Auth
import dev.dvjn.vitals.auth.FileSessionStore
import dev.dvjn.vitals.auth.OAuthClient
import dev.dvjn.vitals.diagnostics.Reporter
import dev.dvjn.vitals.sync.HealthSync
import dev.dvjn.vitals.sync.SyncStateStore
import dev.dvjn.vitals.sync.SyncWorker
import java.io.File
import java.time.Instant
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient

/** The app's long-lived parts, made once per process. */
class AppContainer(val context: Context) {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    private val http = OkHttpClient.Builder()
        .connectTimeout(20, TimeUnit.SECONDS)
        .readTimeout(120, TimeUnit.SECONDS)
        .writeTimeout(120, TimeUnit.SECONDS)
        .build()

    private val prefs = context.getSharedPreferences("settings", Context.MODE_PRIVATE)

    val auth = Auth(
        OAuthClient(http),
        FileSessionStore.create(context),
        context.getSharedPreferences("oauth", Context.MODE_PRIVATE),
    )
    val api = VitalsApi(http, auth)
    val syncState = SyncStateStore(File(context.filesDir, "sync-state.json"))
    val sync = HealthSync(context, api, syncState)

    var syncMinutes: Long
        get() = prefs.getLong("sync_minutes", 60)
        set(value) {
            prefs.edit { putLong("sync_minutes", value) }
            SyncWorker.schedule(context, value)
        }

    fun scheduleSync() = SyncWorker.schedule(context, syncMinutes)

    /** Starts a sync the person asked for, unless one is running; it outlives the screen (see [SyncWorker]). */
    fun syncNow() {
        if (sync.progress.value == null) SyncWorker.runNow(context)
    }

    /** Whether the person has been asked to allow notifications, which show a long sync's progress. */
    var askedNotifications: Boolean
        get() = prefs.getBoolean("asked_notifications", false)
        set(value) = prefs.edit { putBoolean("asked_notifications", value) }

    /**
     * On launch: a run still marked as running died with its process. Reports
     * it as a diagnostic `log`, with why Android says the process ended.
     */
    fun reportInterruptedSync() {
        val since = syncState.state.value.runningSince ?: return
        val exit = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            runCatching {
                context.getSystemService(ActivityManager::class.java)
                    .getHistoricalProcessExitReasons(context.packageName, 0, 1).firstOrNull()
            }.getOrNull()?.let { "exit reason ${it.reason} (${it.description ?: "no description"}), importance ${it.importance}, at ${Instant.ofEpochMilli(it.timestamp)}" }
        } else {
            null
        }
        Reporter.log("Sync running since $since ended with its process: ${exit ?: "exit reason unknown"}", "launch")
        scope.launch { syncState.update { if (it.runningSince == since) it.copy(runningSince = null) else it } }
    }

    suspend fun signOut() {
        SyncWorker.cancel(context)
        auth.signOut()
        syncState.reset()
    }
}
