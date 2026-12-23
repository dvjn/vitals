package dev.dvjn.vitals.sync

import dev.dvjn.vitals.api.ApiException
import dev.dvjn.vitals.api.BatchResult
import dev.dvjn.vitals.auth.SignedOutException
import dev.dvjn.vitals.diagnostics.Breadcrumbs
import dev.dvjn.vitals.health.Batch
import dev.dvjn.vitals.health.BatchBuilder
import dev.dvjn.vitals.health.MAX_BATCH_BYTES
import dev.dvjn.vitals.health.MAX_BATCH_ITEMS
import dev.dvjn.vitals.health.RecordType
import java.io.IOException
import java.time.Duration
import java.time.Instant
import java.time.ZoneId
import kotlinx.coroutines.CancellationException

/** What a running sync is doing, for the main screen and the notification. */
data class SyncProgress(
    /** The record type being read. */
    val label: String,
    /** The week of history being sent, as its days (`Dec 9–15`), or null while reading changes. */
    val week: String? = null,
    val sentThisRun: Long = 0,
    /** Which type this is, from 1, of how many: within the week while sending history, else within the run. */
    val step: Int = 0,
    val steps: Int = 0,
)

/**
 * One run of the sync over the record types the app may read.
 *
 * Types whose history has been sent have a changes token: their changes,
 * upserts and deletions, are read from it and sent, and the next token is
 * saved only after what it covers has been sent.
 *
 * The rest have history to send, and it goes a week at a time, newest first
 * (see [HistoryPlan]): within a week every such type is read, a page at a
 * time, into batches capped by count and bytes, and after each batch is sent
 * the type saves how far back it got, so a run that stops resumes there. A
 * type starts by taking a changes token, so nothing written meanwhile is
 * missed, and by finding its oldest record; one with no records is finished
 * at once, and one whose week reaches its oldest record is finished then (its
 * history is exhausted) and reads changes from its token from then on.
 *
 * A type that fails is left out of the rest of the run and doesn't stop the
 * others; [run] hands each failure to its caller.
 */
class RecordSync(
    private val source: HealthSource,
    private val sendBody: suspend (ByteArray) -> BatchResult,
    private val store: SyncStateStore,
    private val now: () -> Instant = Instant::now,
    private val zone: ZoneId = ZoneId.systemDefault(),
    private val sleep: suspend (Duration) -> Unit = { kotlinx.coroutines.delay(it.toMillis()) },
    private val maxItems: Int = MAX_BATCH_ITEMS,
    private val maxBytes: Int = MAX_BATCH_BYTES,
    private val onProgress: (SyncProgress) -> Unit = {},
) {
    private var sentThisRun = 0L
    private var progress = SyncProgress("")

    suspend fun run(types: List<RecordType>, onFailure: (RecordType, Throwable) -> Unit = { _, e -> throw e }) {
        val failed = mutableSetOf<String>()
        suspend fun attempt(type: RecordType, block: suspend () -> Unit) {
            try {
                block()
            } catch (e: CancellationException) {
                throw e
            } catch (e: SignedOutException) {
                throw e
            } catch (e: Throwable) {
                Breadcrumbs.add("${type.kind} failed: $e")
                failed += type.kind
                onFailure(type, e)
            }
        }

        val ready = types.filter { store.kind(it.kind).exhausted }
        val read = mutableSetOf<String>()
        ready.forEachIndexed { i, type ->
            attempt(type) { if (changes(type, i + 1, ready.size)) read += type.kind }
        }

        history(types.filter { it.kind !in failed && !store.kind(it.kind).exhausted }) { type, block -> attempt(type, block) }

        val fresh = types.filter { it.kind !in failed && it.kind !in read && store.kind(it.kind).exhausted }
        fresh.forEachIndexed { i, type ->
            attempt(type) { check(changes(type, i + 1, fresh.size)) { "Health Connect refused a new changes token" } }
        }
    }

    private suspend fun history(types: List<RecordType>, attempt: suspend (RecordType, suspend () -> Unit) -> Unit) {
        val pending = types.toMutableList()
        for (type in types) {
            var started = false
            attempt(type) { started = start(type) }
            if (!started) pending -= type
        }
        var week = HistoryPlan.weekOf(now(), zone)
        while (pending.isNotEmpty()) {
            val due = pending.filter { HistoryPlan.span(week, store.kind(it.kind)) != null }
            val label = HistoryPlan.label(week, zone, now().atZone(zone).toLocalDate())
            if (due.isNotEmpty()) Breadcrumbs.add("history week $label: ${due.size} types")
            var whole = true
            due.forEachIndexed { i, type ->
                show(SyncProgress(type.label, label, sentThisRun, i + 1, due.size))
                var sent = false
                attempt(type) {
                    sendWeek(type, week)
                    sent = true
                }
                if (!sent) {
                    pending -= type
                    whole = false
                }
            }
            for (type in pending.toList()) {
                if (HistoryPlan.exhausts(week, store.kind(type.kind))) {
                    finish(type)
                    pending -= type
                }
            }
            // Complete through this week, for every type still sending history.
            if (whole) store.update { it.copy(historyThrough = if (pending.isEmpty()) null else week.start.toString()) }
            week = HistoryPlan.previous(week, zone)
        }
    }

    /**
     * Readies a type to send history: a changes token first, then its oldest
     * record as the floor. False when it has no records, and so is finished.
     */
    private suspend fun start(type: RecordType): Boolean {
        if (store.kind(type.kind).pendingToken == null) {
            val token = source.changesToken(type)
            store.updateKind(type.kind) { it.copy(pendingToken = token, historyBefore = now().toString()) }
        }
        if (store.kind(type.kind).historyFloor == null) {
            val oldest = source.oldest(type)
            if (oldest == null) {
                finish(type)
                return false
            }
            store.updateKind(type.kind) { it.copy(historyFloor = oldest.toString()) }
        }
        return true
    }

    /** The type's history is all sent: from here on its changes are read from the token taken before it began. */
    private suspend fun finish(type: RecordType) {
        Breadcrumbs.add("${type.kind} history exhausted")
        store.updateKind(type.kind) {
            it.copy(
                changesToken = it.pendingToken, pendingToken = null, historyBefore = null, historyFloor = null,
                lastSyncAt = now().toString(),
            )
        }
    }

    private suspend fun sendWeek(type: RecordType, week: Window) {
        val span = HistoryPlan.span(week, store.kind(type.kind)) ?: return
        val builder = BatchBuilder(maxItems, maxBytes)
        var pageToken: String? = null
        do {
            val page = source.history(type, span.end, span.start, pageToken)
            page.records.forEach { r -> builder.add(r)?.let { sendHistory(type, it) } }
            pageToken = page.nextPageToken
        } while (pageToken != null)
        builder.finish()?.let { sendHistory(type, it) }
        reached(type, week.start)
    }

    private suspend fun sendHistory(type: RecordType, batch: Batch) {
        send(type, batch)
        batch.oldest?.let { reached(type, it) }
    }

    /** The type's history has been sent back to [at]. */
    private suspend fun reached(type: RecordType, at: Instant) {
        store.updateKind(type.kind) { k ->
            val saved = k.historyBefore?.let(Instant::parse)
            if (saved == null || at.isBefore(saved)) k.copy(historyBefore = at.toString()) else k
        }
    }

    /**
     * Reads and sends a type's changes. False when Health Connect no longer
     * has the token: the type then has history to send again, from a day
     * before its last sync.
     */
    private suspend fun changes(type: RecordType, step: Int, steps: Int): Boolean {
        var token = store.kind(type.kind).changesToken!!
        show(SyncProgress(type.label, null, sentThisRun, step, steps))
        while (true) {
            val page = source.changes(type, token)
            if (page.tokenExpired) {
                Breadcrumbs.add("${type.kind} changes token expired")
                store.updateKind(type.kind) {
                    val last = it.lastSyncAt?.let(Instant::parse)
                    it.copy(
                        changesToken = null, pendingToken = null, historyBefore = null,
                        historyFloor = (last ?: now()).minus(Duration.ofDays(1)).toString(),
                    )
                }
                return false
            }
            val builder = BatchBuilder(maxItems, maxBytes)
            page.records.forEach { r -> builder.add(r)?.let { send(type, it) } }
            page.deleted.forEach { d -> builder.add(d)?.let { send(type, it) } }
            builder.finish()?.let { send(type, it) }
            token = page.nextToken
            store.updateKind(type.kind) { it.copy(changesToken = token, lastSyncAt = now().toString()) }
            if (!page.hasMore) return true
        }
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
        show(progress.copy(sentThisRun = sentThisRun))
    }

    private fun show(p: SyncProgress) {
        progress = p
        onProgress(p)
    }

    private companion object {
        const val SEND_TRIES = 4
    }
}
