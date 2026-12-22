package dev.dvjn.vitals.sync

import android.content.Context
import androidx.health.connect.client.HealthConnectClient
import androidx.health.connect.client.HealthConnectFeatures
import androidx.health.connect.client.changes.DeletionChange
import androidx.health.connect.client.changes.UpsertionChange
import androidx.health.connect.client.request.ChangesTokenRequest
import androidx.health.connect.client.request.ReadRecordsRequest
import androidx.health.connect.client.time.TimeRangeFilter
import dev.dvjn.vitals.api.BatchResult
import dev.dvjn.vitals.api.DeletedRecord
import dev.dvjn.vitals.api.UploadRecord
import dev.dvjn.vitals.api.VitalsApi
import dev.dvjn.vitals.health.BACKGROUND_PERMISSION
import dev.dvjn.vitals.health.RECORD_TYPES
import dev.dvjn.vitals.health.RecordType
import dev.dvjn.vitals.health.batches
import dev.dvjn.vitals.health.recordedAt
import dev.dvjn.vitals.health.toUpload
import java.time.Duration
import java.time.Instant
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex

/** How a run went. */
sealed interface SyncOutcome {
    data object Done : SyncOutcome
    data object AlreadyRunning : SyncOutcome
    data class Failed(val message: String, val retry: Boolean) : SyncOutcome
}

/**
 * Sends Health Connect records to the server. A type's first run takes a
 * changes token, then reads its whole history in windows, newest first,
 * remembering how far it got; after that each run reads the type's changes,
 * upserts and deletions, from its token. A token is saved only once what it
 * covers has been sent, so a run that stops is picked up by the next.
 */
class HealthSync(
    private val context: Context,
    private val api: VitalsApi,
    private val store: SyncStateStore,
    private val now: () -> Instant = Instant::now,
) {
    private val running = Mutex()
    private val _progress = MutableStateFlow<String?>(null)
    val progress: StateFlow<String?> = _progress.asStateFlow()

    suspend fun run(background: Boolean): SyncOutcome {
        if (!running.tryLock()) return SyncOutcome.AlreadyRunning
        try {
            store.update { it.copy(lastRunAt = now().toString()) }
            val outcome = runLocked(background)
            store.update {
                when (outcome) {
                    is SyncOutcome.Failed -> it.copy(lastError = outcome.message)
                    else -> it.copy(lastError = null, lastSuccessAt = now().toString())
                }
            }
            return outcome
        } finally {
            _progress.value = null
            running.unlock()
        }
    }

    private suspend fun runLocked(background: Boolean): SyncOutcome {
        if (HealthConnectClient.getSdkStatus(context) != HealthConnectClient.SDK_AVAILABLE) {
            return SyncOutcome.Failed("Health Connect isn't available. Install or update it.", retry = false)
        }
        val client = HealthConnectClient.getOrCreate(context)
        val granted = client.permissionController.getGrantedPermissions()
        if (background && BACKGROUND_PERMISSION !in granted &&
            client.features.getFeatureStatus(HealthConnectFeatures.FEATURE_READ_HEALTH_DATA_IN_BACKGROUND) ==
            HealthConnectFeatures.FEATURE_STATUS_AVAILABLE
        ) {
            return SyncOutcome.Failed("Background reads aren't allowed. Allow them under Health.", retry = false)
        }
        val types = RECORD_TYPES.filter { it.readPermission in granted }
        if (types.isEmpty()) return SyncOutcome.Failed("No record types are allowed. Allow them under Health.", retry = false)

        var firstError: SyncOutcome.Failed? = null
        for (type in types) {
            try {
                syncType(client, type)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                val failed = SyncOutcome.Failed("${type.label}: ${e.message ?: e::class.simpleName}", retry = true)
                if (firstError == null) firstError = failed
            }
        }
        return firstError ?: SyncOutcome.Done
    }

    private suspend fun syncType(client: HealthConnectClient, type: RecordType, again: Boolean = false) {
        var st = store.kind(type.kind)
        if (st.changesToken == null) {
            if (st.pendingToken == null) {
                val token = client.getChangesToken(ChangesTokenRequest(setOf(type.type)))
                store.updateKind(type.kind) { it.copy(pendingToken = token, historyBefore = now().toString()) }
                st = store.kind(type.kind)
            }
            readHistory(client, type, st)
            store.updateKind(type.kind) {
                it.copy(
                    changesToken = it.pendingToken, pendingToken = null, historyBefore = null, historyFloor = null,
                    lastSyncAt = now().toString(),
                )
            }
        }

        var token = store.kind(type.kind).changesToken!!
        _progress.value = "Reading changes to ${type.label.lowercase()}"
        while (true) {
            val response = client.getChanges(token)
            if (response.changesTokenExpired) {
                check(!again) { "Health Connect refused a new changes token" }
                store.updateKind(type.kind) {
                    val last = it.lastSyncAt?.let(Instant::parse)
                    it.copy(
                        changesToken = null, pendingToken = null, historyBefore = null,
                        historyFloor = last?.minus(Duration.ofDays(1))?.toString(),
                    )
                }
                return syncType(client, type, again = true)
            }
            val records = response.changes.filterIsInstance<UpsertionChange>()
                .mapNotNull { it.record.toUpload() }
                .filter { it.kind == type.kind }
            val deleted = response.changes.filterIsInstance<DeletionChange>().map { DeletedRecord(type.kind, it.recordId) }
            send(type, records, deleted)
            token = response.nextChangesToken
            store.updateKind(type.kind) { it.copy(changesToken = token, lastSyncAt = now().toString()) }
            if (!response.hasMore) break
        }
    }

    private suspend fun readHistory(client: HealthConnectClient, type: RecordType, st: KindState) {
        var end = Instant.parse(st.historyBefore!!)
        val floor = st.historyFloor?.let(Instant::parse)
            ?: oldest(client, type, end)?.also { f -> store.updateKind(type.kind) { it.copy(historyFloor = f.toString()) } }
            ?: return
        while (end.isAfter(floor)) {
            val start = maxOf(end.minus(WINDOW), floor)
            _progress.value = "Reading ${type.label.lowercase()} back to ${start.toString().take(10)}"
            // Windows overlap by a day so a record across a boundary is read whichever way Health Connect filters intervals.
            val records = readAll(client, type, TimeRangeFilter.between(start.minus(OVERLAP), end))
            send(type, records, emptyList())
            end = start
            store.updateKind(type.kind) { it.copy(historyBefore = end.toString()) }
        }
    }

    private suspend fun oldest(client: HealthConnectClient, type: RecordType, before: Instant): Instant? =
        client.readRecords(ReadRecordsRequest(type.type, TimeRangeFilter.before(before), ascendingOrder = true, pageSize = 1))
            .records.firstOrNull()?.recordedAt()

    private suspend fun readAll(client: HealthConnectClient, type: RecordType, range: TimeRangeFilter): List<UploadRecord> {
        val out = mutableListOf<UploadRecord>()
        var page: String? = null
        do {
            val response = client.readRecords(ReadRecordsRequest(type.type, range, pageSize = PAGE_SIZE, pageToken = page))
            response.records.mapNotNullTo(out) { it.toUpload() }
            page = response.pageToken
        } while (page != null)
        return out
    }

    private suspend fun send(type: RecordType, records: List<UploadRecord>, deleted: List<DeletedRecord>) {
        for (batch in batches(records, deleted)) {
            val result = api.sendRecords(batch.body)
            store.updateKind(type.kind) {
                it.copy(
                    recordsSent = it.recordsSent + batch.records,
                    deletionsSent = it.deletionsSent + batch.deletions,
                    result = it.result + result,
                )
            }
        }
    }

    private companion object {
        val WINDOW: Duration = Duration.ofDays(30)
        val OVERLAP: Duration = Duration.ofDays(1)
        const val PAGE_SIZE = 1000
    }
}

fun BatchResult.total() = created + changed + unchanged + deleted
