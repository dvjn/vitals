package dev.dvjn.vitals

import android.content.Context
import androidx.core.content.edit
import dev.dvjn.vitals.api.VitalsApi
import dev.dvjn.vitals.auth.Auth
import dev.dvjn.vitals.auth.FileSessionStore
import dev.dvjn.vitals.auth.OAuthClient
import dev.dvjn.vitals.sync.HealthSync
import dev.dvjn.vitals.sync.SyncStateStore
import dev.dvjn.vitals.sync.SyncWorker
import java.io.File
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import okhttp3.OkHttpClient

/** The app's long-lived parts, made once per process. */
class AppContainer(private val context: Context) {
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

    suspend fun signOut() {
        SyncWorker.cancel(context)
        auth.signOut()
        syncState.reset()
    }
}
