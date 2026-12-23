package dev.dvjn.vitals.sync

import dev.dvjn.vitals.api.ApiException
import dev.dvjn.vitals.api.BatchResult
import dev.dvjn.vitals.diagnostics.Breadcrumbs
import dev.dvjn.vitals.health.Batch
import dev.dvjn.vitals.health.BatchBuilder
import dev.dvjn.vitals.health.MAX_BATCH_BYTES
import dev.dvjn.vitals.health.MAX_BATCH_ITEMS
import dev.dvjn.vitals.health.RecordType
import java.io.IOException
import java.time.Duration
import java.time.Instant

/** What a running sync is doing, for the main screen and the notification. */
data class SyncProgress(
    val label: String,
    /** How far back history has been sent, as a date, or null while reading changes. */
    val reached: String? = null,
    val sentThisRun: Long = 0,
    /** Which of the run's record types this is, from 1, and how many the run has. */
    val step: Int = 0,
    val steps: Int = 0,
)

/**
 * Syncs one record type at a time. A type's first sync takes a changes token,
 * then streams its whole history newest first, a page at a time, into batches
 * capped by count and bytes; after each batch is sent it saves how far back it
 * got, so a sync that stops resumes there (a day early, as records at the
 * boundary may not all have been sent). Once history is sent the token is
 * kept, and later syncs read the type's changes, upserts and deletions, saving
 * the next token only after what it covers has been sent.
 */
class TypeSync(
    private val source: HealthSource,
    private val sendBody: suspend (ByteArray) -> BatchResult,
    private val store: SyncStateStore,
    private val now: () -> Instant = Instant::now,
    private val sleep: suspend (Duration) -> Unit = { kotlinx.coroutines.delay(it.toMillis()) },
    private val maxItems: Int = MAX_BATCH_ITEMS,
    private val maxBytes: Int = MAX_BATCH_BYTES,
    private val onProgress: (SyncProgress) -> Unit = {},
) {
    private var sentThisRun = 0L

    suspend fun sync(type: RecordType, again: Boolean = false) {
        var st = store.kind(type.kind)
        if (st.changesToken == null) {
            if (st.pendingToken == null) {
                val token = source.changesToken(type)
                store.updateKind(type.kind) { it.copy(pendingToken = token, historyBefore = now().toString()) }
                st = store.kind(type.kind)
            }
            readHistory(type, st)
            store.updateKind(type.kind) {
                it.copy(
                    changesToken = it.pendingToken, pendingToken = null, historyBefore = null, historyFloor = null,
                    lastSyncAt = now().toString(),
                )
            }
        }

        var token = store.kind(type.kind).changesToken!!
        onProgress(SyncProgress("${type.label}: changes", sentThisRun = sentThisRun))
        while (true) {
            val page = source.changes(type, token)
            if (page.tokenExpired) {
                check(!again) { "Health Connect refused a new changes token" }
                Breadcrumbs.add("${type.kind} changes token expired")
                store.updateKind(type.kind) {
                    val last = it.lastSyncAt?.let(Instant::parse)
                    it.copy(
                        changesToken = null, pendingToken = null, historyBefore = null,
                        historyFloor = last?.minus(Duration.ofDays(1))?.toString(),
                    )
                }
                return sync(type, again = true)
            }
            val builder = BatchBuilder(maxItems, maxBytes)
            page.records.forEach { r -> builder.add(r)?.let { send(type, it) } }
            page.deleted.forEach { d -> builder.add(d)?.let { send(type, it) } }
            builder.finish()?.let { send(type, it) }
            token = page.nextToken
            store.updateKind(type.kind) { it.copy(changesToken = token, lastSyncAt = now().toString()) }
            if (!page.hasMore) break
        }
    }

    private suspend fun readHistory(type: RecordType, st: KindState) {
        val floor = st.historyFloor?.let(Instant::parse)
        // Resume a day later than saved: records at the boundary may not all have been sent, and sending one again changes nothing.
        val before = Instant.parse(st.historyBefore!!).plus(OVERLAP)
        val builder = BatchBuilder(maxItems, maxBytes)
        var pageToken: String? = null
        var pages = 0
        Breadcrumbs.add("${type.kind} history before $before${floor?.let { ", from $it" } ?: ""}")
        do {
            val page = source.history(type, before, floor, pageToken)
            pages++
            if (pages % 20 == 1) Breadcrumbs.add("${type.kind} page $pages: ${page.size} records")
            page.records.forEach { r -> builder.add(r)?.let { sendHistory(type, it) } }
            pageToken = page.nextPageToken
        } while (pageToken != null)
        builder.finish()?.let { sendHistory(type, it) }
        Breadcrumbs.add("${type.kind} history sent in $pages pages")
    }

    private suspend fun sendHistory(type: RecordType, batch: Batch) {
        send(type, batch)
        val oldest = batch.oldest ?: return
        store.updateKind(type.kind) { k ->
            val saved = k.historyBefore?.let(Instant::parse)
            if (saved == null || oldest.isBefore(saved)) k.copy(historyBefore = oldest.toString()) else k
        }
        onProgress(SyncProgress("${type.label}: history", oldest.toString().take(10), sentThisRun))
    }

    private suspend fun send(type: RecordType, batch: Batch) {
        var wait = Duration.ofSeconds(5)
        var attempt = 0
        var sent: BatchResult? = null
        while (sent == null) {
            try {
                sent = sendBody(batch.body)
            } catch (e: ApiException) {
                if (e.code < 500 && e.code != 429) throw e
                if (++attempt >= SEND_TRIES) throw e
                Breadcrumbs.add("${type.kind} send got ${e.code}, waiting ${wait.seconds} s")
            } catch (e: IOException) {
                if (++attempt >= SEND_TRIES) throw e
                Breadcrumbs.add("${type.kind} send failed ($e), waiting ${wait.seconds} s")
            }
            if (sent == null) {
                sleep(wait)
                wait = wait.multipliedBy(3)
            }
        }
        val result: BatchResult = sent
        sentThisRun += batch.records + batch.deletions
        store.updateKind(type.kind) {
            it.copy(
                recordsSent = it.recordsSent + batch.records,
                deletionsSent = it.deletionsSent + batch.deletions,
                result = it.result + result,
            )
        }
        if (sentThisRun % 20_000 < batch.records + batch.deletions) {
            Breadcrumbs.add("${type.kind} sent ${batch.records}+${batch.deletions} in ${batch.bytes} bytes: $result")
        }
        onProgress(SyncProgress("${type.label}: ${if (batch.oldest != null) "history" else "changes"}", batch.oldest?.toString()?.take(10), sentThisRun))
    }

    private companion object {
        val OVERLAP: Duration = Duration.ofDays(1)
        const val SEND_TRIES = 4
    }
}
