package dev.dvjn.vitals.sync

import android.os.Build
import androidx.annotation.RequiresApi
import androidx.health.connect.client.HealthConnectClient
import androidx.health.connect.client.changes.DeletionChange
import androidx.health.connect.client.changes.UpsertionChange
import androidx.health.connect.client.request.ChangesTokenRequest
import androidx.health.connect.client.request.ReadRecordsRequest
import androidx.health.connect.client.time.TimeRangeFilter
import dev.dvjn.vitals.api.DeletedRecord
import dev.dvjn.vitals.api.UploadRecord
import dev.dvjn.vitals.diagnostics.Breadcrumbs
import dev.dvjn.vitals.health.RecordType
import dev.dvjn.vitals.health.toUpload
import java.time.Duration
import java.time.Instant
import kotlinx.coroutines.delay

/** One page of a type's history, newest first; its records are made as they're taken. */
class RecordPage(val records: Sequence<UploadRecord>, val size: Int, val nextPageToken: String?)

/** One page of a type's changes. */
class ChangesPage(
    val records: Sequence<UploadRecord>,
    val deleted: List<DeletedRecord>,
    val nextToken: String,
    val hasMore: Boolean,
    val tokenExpired: Boolean,
)

/** Where the sync reads records from: Health Connect, or a fake in tests. */
interface HealthSource {
    suspend fun changesToken(type: RecordType): String

    /** Records that start before [before] and, with a [floor], at or after it, newest first. */
    suspend fun history(type: RecordType, before: Instant, floor: Instant?, pageToken: String?): RecordPage

    /** When the type's oldest record is from, or null when it has none. */
    suspend fun oldest(type: RecordType): Instant?

    suspend fun changes(type: RecordType, token: String): ChangesPage
}

/** Health Connect is reading too much too fast; wait and ask again. */
class RateLimitedException(cause: Throwable) : Exception("Health Connect's rate limit was reached; the sync carries on later.", cause)

/**
 * Reads Health Connect a page at a time. Types whose records hold series of
 * samples (a day of heart rate can hold thousands) are read in small pages,
 * so a page fits in memory. A call Health Connect refuses for its rate limit
 * is tried again after a growing wait, about 15 minutes in all.
 */
class HealthConnectSource(
    private val client: HealthConnectClient,
    private val sleep: suspend (Duration) -> Unit = { delay(it.toMillis()) },
) : HealthSource {
    override suspend fun changesToken(type: RecordType): String =
        backoff("changes token") { client.getChangesToken(ChangesTokenRequest(setOf(type.type))) }

    override suspend fun history(type: RecordType, before: Instant, floor: Instant?, pageToken: String?): RecordPage {
        val range = if (floor == null) TimeRangeFilter.before(before) else TimeRangeFilter.between(floor, before)
        val response = backoff("read ${type.kind}") {
            client.readRecords(
                ReadRecordsRequest(type.type, range, ascendingOrder = false, pageSize = pageSize(type), pageToken = pageToken),
            )
        }
        return RecordPage(
            response.records.asSequence().mapNotNull { it.toUpload() },
            response.records.size,
            response.pageToken?.takeIf { it.isNotEmpty() },
        )
    }

    override suspend fun oldest(type: RecordType): Instant? {
        val response = backoff("oldest ${type.kind}") {
            client.readRecords(
                ReadRecordsRequest(type.type, TimeRangeFilter.after(Instant.EPOCH), ascendingOrder = true, pageSize = OLDEST_PAGE),
            )
        }
        return response.records.firstNotNullOfOrNull { r -> r.toUpload()?.let { runCatching { Instant.parse(it.recordedAt) }.getOrNull() } }
    }

    override suspend fun changes(type: RecordType, token: String): ChangesPage {
        val response = backoff("changes ${type.kind}") { client.getChanges(token) }
        return ChangesPage(
            response.changes.asSequence().filterIsInstance<UpsertionChange>().mapNotNull { it.record.toUpload() }
                .filter { it.kind == type.kind },
            response.changes.filterIsInstance<DeletionChange>().map { DeletedRecord(type.kind, it.recordId) },
            response.nextChangesToken,
            response.hasMore,
            response.changesTokenExpired,
        )
    }

    private suspend fun <T> backoff(what: String, call: suspend () -> T): T {
        var wait = Duration.ofSeconds(15)
        repeat(RATE_LIMIT_TRIES) { attempt ->
            try {
                return call()
            } catch (e: Exception) {
                if (!isRateLimit(e)) throw e
                if (attempt == RATE_LIMIT_TRIES - 1) throw RateLimitedException(e)
                Breadcrumbs.add("$what rate limited, waiting ${wait.seconds} s: ${e.message}")
                sleep(wait)
                wait = minOf(wait.multipliedBy(2), Duration.ofMinutes(5))
            }
        }
        error("unreachable")
    }

    companion object {
        private const val RATE_LIMIT_TRIES = 7
        private const val OLDEST_PAGE = 5
        private val SERIES = setOf("heart_rate", "speed", "power", "skin_temperature")

        fun pageSize(type: RecordType) = if (type.kind in SERIES) 50 else 1000

        /** Health Connect's rate limit, however the client library hands it over. */
        fun isRateLimit(e: Throwable): Boolean = generateSequence(e) { it.cause }.take(8).any { t ->
            val message = t.message.orEmpty().lowercase()
            "rate limit" in message || "quota" in message ||
                (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE && t.isPlatformRateLimit())
        }

        @RequiresApi(Build.VERSION_CODES.UPSIDE_DOWN_CAKE)
        private fun Throwable.isPlatformRateLimit(): Boolean =
            this is android.health.connect.HealthConnectException &&
                errorCode == android.health.connect.HealthConnectException.ERROR_RATE_LIMIT_EXCEEDED
    }
}
