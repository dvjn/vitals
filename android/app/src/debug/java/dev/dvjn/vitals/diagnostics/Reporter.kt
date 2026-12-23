package dev.dvjn.vitals.diagnostics

import android.content.Context
import android.os.Build
import android.os.Process
import androidx.health.connect.client.HealthConnectClient
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.BuildConfig
import dev.dvjn.vitals.api.ApiException
import dev.dvjn.vitals.auth.SignedOutException
import java.io.File
import java.time.Instant
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import kotlinx.serialization.json.putJsonObject

/**
 * Debug builds send crash and diagnostic reports to the server
 * (`POST /api/diagnostics`): a crash is written to a file as the app dies and
 * sent on the next launch; an error the app caught, and a note of a sync that
 * stopped without one, are sent at once. Each holds
 * the app, device and Health Connect versions, the stack trace, the latest
 * breadcrumbs and the app's own Logcat tail.
 */
object Reporter {
    private const val MAX_BYTES = 900_000
    private lateinit var container: AppContainer
    private lateinit var dir: File
    private val sending = Mutex()

    fun install(container: AppContainer) {
        this.container = container
        dir = File(container.context.filesDir, "reports").apply { mkdirs() }
        val previous = Thread.getDefaultUncaughtExceptionHandler()
        Thread.setDefaultUncaughtExceptionHandler { thread, error ->
            runCatching { write(report("crash", error, "uncaught on ${thread.name}")) }
            previous?.uncaughtException(thread, error)
        }
        sendPending()
    }

    /** Sends a caught error now, or keeps it for the next launch if it can't be sent. */
    fun error(error: Throwable, where: String) {
        if (!::container.isInitialized || error is CancellationException) return
        runCatching { write(report("error", error, where)) }
        sendPending()
    }

    /** Sends a note of something that isn't an error but is worth knowing: a sync the system stopped. */
    fun log(message: String, where: String) {
        if (!::container.isInitialized) return
        runCatching { write(report("log", null, where, message)) }
        sendPending()
    }

    private fun sendPending() {
        container.scope.launch {
            sending.withLock {
                val files = dir.listFiles { f -> f.name.endsWith(".json") }?.sortedBy { it.name }.orEmpty()
                for (file in files) {
                    try {
                        container.api.sendReport(file.readText())
                        file.delete()
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: SignedOutException) {
                        return@withLock
                    } catch (e: ApiException) {
                        // The server refused this one (too large, invalid); it won't take it later either.
                        if (e.code in 400..499 && e.code != 401 && e.code != 429) file.delete() else return@withLock
                    } catch (e: Exception) {
                        Breadcrumbs.add("report not sent: ${e.message}")
                        return@withLock
                    }
                }
            }
        }
    }

    private fun write(report: String) {
        val file = File(dir, "${System.currentTimeMillis()}-${(0..9999).random()}.json")
        val tmp = File(dir, file.name + ".tmp")
        tmp.writeText(report)
        tmp.renameTo(file)
        // Keep the newest few.
        dir.listFiles { f -> f.name.endsWith(".json") }?.sortedByDescending { it.name }?.drop(20)?.forEach { it.delete() }
    }

    private fun report(kind: String, error: Throwable?, where: String, message: String? = null): String {
        val context = container.context
        val base = buildJsonObject {
            put("kind", kind)
            put("at", Instant.now().toString())
            put("where", where)
            put("message", message ?: "${error!!::class.java.name}: ${error.message}")
            if (error != null) put("stack", error.stackTraceToString().take(200_000))
            putJsonObject("app") {
                put("version", BuildConfig.VERSION_NAME)
                put("version_code", BuildConfig.VERSION_CODE)
                put("build", BuildConfig.BUILD_TYPE)
            }
            putJsonObject("device") {
                put("manufacturer", Build.MANUFACTURER)
                put("model", Build.MODEL)
                put("android", Build.VERSION.RELEASE)
                put("sdk", Build.VERSION.SDK_INT)
                put("max_heap_mb", Runtime.getRuntime().maxMemory() / (1024 * 1024))
                put("used_heap_mb", (Runtime.getRuntime().totalMemory() - Runtime.getRuntime().freeMemory()) / (1024 * 1024))
            }
            putJsonObject("health_connect") {
                put("sdk_status", runCatching { HealthConnectClient.getSdkStatus(context) }.getOrDefault(-1))
                healthConnectVersion(context)?.let { put("version", it) }
            }
            putJsonArray("breadcrumbs") { Breadcrumbs.snapshot().forEach { add(JsonPrimitive(it)) } }
        }
        val log = logcat()
        val room = MAX_BYTES - base.toString().toByteArray().size
        return JsonObject(base + ("logcat" to JsonPrimitive(log.takeLast(room.coerceAtLeast(0) / 2))))
            .toString()
    }

    private fun healthConnectVersion(context: Context): String? {
        val pm = context.packageManager
        for (pkg in listOf("com.google.android.healthconnect.controller", "com.google.android.apps.healthdata", "com.android.healthconnect.controller")) {
            try {
                @Suppress("DEPRECATION")
                val info = pm.getPackageInfo(pkg, 0)
                return "$pkg ${info.versionName}"
            } catch (_: Exception) {
            }
        }
        return null
    }

    /** The app's own Logcat, its latest few hundred lines. */
    private fun logcat(): String = runCatching {
        val p = ProcessBuilder("logcat", "-d", "-t", "400", "--pid", Process.myPid().toString())
            .redirectErrorStream(true).start()
        val text = p.inputStream.bufferedReader().readText()
        p.waitFor(3, TimeUnit.SECONDS)
        text
    }.getOrDefault("")
}
