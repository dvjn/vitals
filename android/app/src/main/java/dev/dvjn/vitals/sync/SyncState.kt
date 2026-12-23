package dev.dvjn.vitals.sync

import dev.dvjn.vitals.api.BatchResult
import dev.dvjn.vitals.api.json
import java.io.File
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.Serializable

/** Where one record type's sync stands, and what the server made of what it sent. */
@Serializable
data class KindState(
    /** The changes token to read from; set once the type's history has been sent. */
    val changesToken: String? = null,
    /** The token taken before reading history, so nothing written meanwhile is missed. */
    val pendingToken: String? = null,
    /** History has been sent back to here (an instant); null before it starts and once it's exhausted. */
    val historyBefore: String? = null,
    /** How far back history is read: the type's oldest record, or, after a token expired, a day before the last sync. */
    val historyFloor: String? = null,
    val lastSyncAt: String? = null,
    val recordsSent: Long = 0,
    val deletionsSent: Long = 0,
    val result: BatchResult = BatchResult(),
) {
    /** The type's history has all been sent, back to its oldest record: it has a changes token to read from. */
    val exhausted: Boolean get() = changesToken != null
}

@Serializable
data class SyncState(
    val kinds: Map<String, KindState> = emptyMap(),
    val lastRunAt: String? = null,
    val lastSuccessAt: String? = null,
    val lastError: String? = null,
    /** The last error's stack trace, to copy or share; kept until the next error. */
    val lastErrorTrace: String? = null,
    val lastErrorAt: String? = null,
    /** Every type still sending history has sent it back to here, the start of a week; null when none is. */
    val historyThrough: String? = null,
    /** When the run in flight began; still set on a later launch if the process died under it. */
    val runningSince: String? = null,
)

/** The sync state, kept as JSON in the app's files and shown as it changes. */
class SyncStateStore(private val file: File) {
    private val mutex = Mutex()
    private val _state = MutableStateFlow(load())
    val state: StateFlow<SyncState> = _state.asStateFlow()

    fun kind(kind: String): KindState = _state.value.kinds[kind] ?: KindState()

    suspend fun update(change: (SyncState) -> SyncState) = mutex.withLock {
        val next = change(_state.value)
        _state.value = next
        val tmp = File(file.parentFile, file.name + ".tmp")
        tmp.writeText(json.encodeToString(SyncState.serializer(), next))
        tmp.renameTo(file)
    }

    suspend fun updateKind(kind: String, change: (KindState) -> KindState) =
        update { it.copy(kinds = it.kinds + (kind to change(it.kinds[kind] ?: KindState()))) }

    suspend fun reset() = update { SyncState() }

    private fun load(): SyncState =
        runCatching { json.decodeFromString(SyncState.serializer(), file.readText()) }.getOrDefault(SyncState())
}
