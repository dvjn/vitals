package dev.dvjn.vitals.sync

import android.content.Context
import androidx.health.connect.client.HealthConnectClient
import androidx.health.connect.client.HealthConnectFeatures
import dev.dvjn.vitals.api.BatchResult
import dev.dvjn.vitals.api.VitalsApi
import dev.dvjn.vitals.auth.SignedOutException
import dev.dvjn.vitals.diagnostics.Breadcrumbs
import dev.dvjn.vitals.diagnostics.Reporter
import dev.dvjn.vitals.health.BACKGROUND_PERMISSION
import dev.dvjn.vitals.health.RECORD_TYPES
import java.time.Instant
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.withContext

/** How a run went. */
sealed interface SyncOutcome {
    data object Done : SyncOutcome
    data object AlreadyRunning : SyncOutcome
    data class Failed(val message: String, val retry: Boolean) : SyncOutcome
}

/**
 * Sends Health Connect records to the server, each allowed type in turn (see
 * [TypeSync]). A run never throws: whatever goes wrong, out of memory
 * included, ends the run as [SyncOutcome.Failed], with its message and stack
 * trace kept in the sync state for the main screen. A type that fails
 * doesn't stop the others. A run that is cancelled (the system stopped its
 * worker) rethrows, having noted that it's no longer running.
 */
class HealthSync(
    private val context: Context,
    private val api: VitalsApi,
    private val store: SyncStateStore,
    private val now: () -> Instant = Instant::now,
) {
    private val running = Mutex()
    private val _progress = MutableStateFlow<SyncProgress?>(null)
    val progress: StateFlow<SyncProgress?> = _progress.asStateFlow()

    suspend fun run(background: Boolean): SyncOutcome {
        if (!running.tryLock()) return SyncOutcome.AlreadyRunning
        try {
            _progress.value = SyncProgress("Starting")
            store.update { it.copy(lastRunAt = now().toString(), runningSince = now().toString()) }
            Breadcrumbs.add("sync start, background=$background")
            var trace: String? = null
            val outcome = try {
                runLocked(background) { trace = it }
            } catch (e: CancellationException) {
                Breadcrumbs.add("sync stopped: ${e.message}")
                withContext(NonCancellable) { store.update { it.copy(runningSince = null) } }
                throw e
            } catch (e: SignedOutException) {
                SyncOutcome.Failed(e.message ?: "Signed out.", retry = false)
            } catch (e: Throwable) {
                Reporter.error(e, "sync")
                trace = e.stackTraceToString()
                SyncOutcome.Failed(describe(e), retry = true)
            }
            Breadcrumbs.add("sync end: $outcome")
            store.update {
                when (outcome) {
                    is SyncOutcome.Failed -> it.copy(
                        runningSince = null,
                        lastError = outcome.message,
                        lastErrorTrace = trace ?: it.lastErrorTrace,
                        lastErrorAt = now().toString(),
                    )
                    else -> it.copy(runningSince = null, lastError = null, lastSuccessAt = now().toString())
                }
            }
            return outcome
        } finally {
            _progress.value = null
            running.unlock()
        }
    }

    private suspend fun runLocked(background: Boolean, onTrace: (String) -> Unit): SyncOutcome {
        if (HealthConnectClient.getSdkStatus(context) != HealthConnectClient.SDK_AVAILABLE) {
            return SyncOutcome.Failed("Health Connect isn't available. Install or update it.", retry = false)
        }
        val client = HealthConnectClient.getOrCreate(context)
        val granted = client.permissionController.getGrantedPermissions()
        if (background && BACKGROUND_PERMISSION !in granted &&
            client.features.getFeatureStatus(HealthConnectFeatures.FEATURE_READ_HEALTH_DATA_IN_BACKGROUND) ==
            HealthConnectFeatures.FEATURE_STATUS_AVAILABLE
        ) {
            return SyncOutcome.Failed("Background reads aren't allowed. Allow them under Health Connect.", retry = false)
        }
        val types = RECORD_TYPES.filter { it.readPermission in granted }
        if (types.isEmpty()) return SyncOutcome.Failed("No record types are allowed. Allow them under Health Connect.", retry = false)

        var step = 0
        val sync = TypeSync(
            source = HealthConnectSource(client),
            sendBody = api::sendRecords,
            store = store,
            now = now,
            onProgress = { _progress.value = it.copy(step = step, steps = types.size) },
        )
        var firstError: SyncOutcome.Failed? = null
        for (type in types) {
            step++
            _progress.value = (_progress.value ?: SyncProgress("")).copy(label = type.label, reached = null, step = step, steps = types.size)
            try {
                sync.sync(type)
            } catch (e: CancellationException) {
                throw e
            } catch (e: SignedOutException) {
                throw e
            } catch (e: Throwable) {
                Breadcrumbs.add("${type.kind} failed: $e")
                Reporter.error(e, "sync ${type.kind}")
                if (firstError == null) {
                    firstError = SyncOutcome.Failed("${type.label}: ${describe(e)}", retry = true)
                    onTrace(e.stackTraceToString())
                }
            }
        }
        return firstError ?: SyncOutcome.Done
    }

    private fun describe(e: Throwable): String = when (e) {
        is OutOfMemoryError -> "Ran out of memory."
        else -> e.message ?: e::class.java.simpleName
    }
}

fun BatchResult.total() = created + changed + unchanged + deleted
