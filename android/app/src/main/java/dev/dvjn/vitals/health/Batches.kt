package dev.dvjn.vitals.health

import dev.dvjn.vitals.api.DeletedRecord
import dev.dvjn.vitals.api.UploadRecord
import dev.dvjn.vitals.api.json
import java.io.ByteArrayOutputStream
import java.time.Instant

/**
 * The server takes up to 5,000 records and deletions a request and 64 MiB; a
 * batch stays well inside both, and small enough to build in a phone's memory.
 */
const val MAX_BATCH_ITEMS = 2_000
const val MAX_BATCH_BYTES = 8 * 1024 * 1024

/** One request body for the sync API, already encoded as UTF-8 JSON. */
class Batch(
    val body: ByteArray,
    val records: Int,
    val deletions: Int,
    /** The earliest `recorded_at` of its records, null without records. */
    val oldest: Instant?,
) {
    val bytes: Int get() = body.size
}

/**
 * Builds request bodies one record or deletion at a time, holding only the
 * batch being filled. Adding an item that would take the batch past
 * [maxItems] or [maxBytes] first hands back the batch so far, to be sent; an
 * item bigger than [maxBytes] on its own still gets a batch of its own.
 * Records go before deletions in a body, as the server stores them.
 */
class BatchBuilder(
    private val maxItems: Int = MAX_BATCH_ITEMS,
    private val maxBytes: Int = MAX_BATCH_BYTES,
) {
    private val records = ByteArrayOutputStream()
    private val deletions = ByteArrayOutputStream()
    private var recordCount = 0
    private var deletionCount = 0
    private var oldest: Instant? = null

    val isEmpty: Boolean get() = recordCount + deletionCount == 0

    /** Adds a record; returns the full batch it didn't fit in, if any. */
    fun add(record: UploadRecord): Batch? {
        val item = json.encodeToString(UploadRecord.serializer(), record).encodeToByteArray()
        val full = flushIfFull(item.size)
        append(records, recordCount, item)
        recordCount++
        val at = runCatching { Instant.parse(record.recordedAt) }.getOrNull()
        if (at != null && (oldest == null || at.isBefore(oldest))) oldest = at
        return full
    }

    /** Adds a deletion; returns the full batch it didn't fit in, if any. */
    fun add(deletion: DeletedRecord): Batch? {
        val item = json.encodeToString(DeletedRecord.serializer(), deletion).encodeToByteArray()
        val full = flushIfFull(item.size)
        append(deletions, deletionCount, item)
        deletionCount++
        return full
    }

    /** The batch being filled, if it holds anything; the builder starts over. */
    fun finish(): Batch? {
        if (isEmpty) return null
        val body = ByteArrayOutputStream(size() + 1).apply {
            write(PREFIX)
            records.writeTo(this)
            write(MIDDLE)
            deletions.writeTo(this)
            write(SUFFIX)
        }.toByteArray()
        val batch = Batch(body, recordCount, deletionCount, oldest)
        records.reset()
        deletions.reset()
        recordCount = 0
        deletionCount = 0
        oldest = null
        return batch
    }

    private fun size() = PREFIX.size + MIDDLE.size + SUFFIX.size + records.size() + deletions.size()

    private fun flushIfFull(itemBytes: Int): Batch? =
        if (!isEmpty && (recordCount + deletionCount + 1 > maxItems || size() + itemBytes + 1 > maxBytes)) finish() else null

    private fun append(to: ByteArrayOutputStream, count: Int, item: ByteArray) {
        if (count > 0) to.write(','.code)
        to.write(item)
    }

    private companion object {
        val PREFIX = "{\"records\":[".encodeToByteArray()
        val MIDDLE = "],\"deleted\":[".encodeToByteArray()
        val SUFFIX = "]}".encodeToByteArray()
    }
}

/** Splits records and deletions into batches, as [BatchBuilder] does. */
fun batches(
    records: List<UploadRecord>,
    deleted: List<DeletedRecord>,
    maxItems: Int = MAX_BATCH_ITEMS,
    maxBytes: Int = MAX_BATCH_BYTES,
): List<Batch> {
    val builder = BatchBuilder(maxItems, maxBytes)
    val out = mutableListOf<Batch>()
    records.forEach { r -> builder.add(r)?.let(out::add) }
    deleted.forEach { d -> builder.add(d)?.let(out::add) }
    builder.finish()?.let(out::add)
    return out
}
