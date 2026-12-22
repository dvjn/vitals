package dev.dvjn.vitals.health

import dev.dvjn.vitals.api.DeletedRecord
import dev.dvjn.vitals.api.UploadRecord
import dev.dvjn.vitals.api.json

/** The server takes up to 5,000 records and deletions a request and 64 MiB. */
const val MAX_BATCH_ITEMS = 1_000
const val MAX_BATCH_BYTES = 8 * 1024 * 1024

/** One request body for the sync API, already encoded. */
class Batch(val body: String, val records: Int, val deletions: Int)

/**
 * Splits records and deletions into request bodies of at most [maxItems] items
 * and about [maxBytes] bytes each. A record bigger than [maxBytes] on its own
 * still gets a batch of its own. Records go before deletions, as the server
 * stores them.
 */
fun batches(
    records: List<UploadRecord>,
    deleted: List<DeletedRecord>,
    maxItems: Int = MAX_BATCH_ITEMS,
    maxBytes: Int = MAX_BATCH_BYTES,
): List<Batch> {
    val out = mutableListOf<Batch>()
    val recs = mutableListOf<String>()
    val dels = mutableListOf<String>()
    var bytes = 0

    fun flush() {
        if (recs.isEmpty() && dels.isEmpty()) return
        val body = buildString {
            append("{\"records\":[")
            recs.joinTo(this, ",")
            append("],\"deleted\":[")
            dels.joinTo(this, ",")
            append("]}")
        }
        out += Batch(body, recs.size, dels.size)
        recs.clear()
        dels.clear()
        bytes = 0
    }

    fun add(item: String, into: MutableList<String>) {
        val size = item.toByteArray().size + 1
        if (recs.size + dels.size >= maxItems || (bytes > 0 && bytes + size > maxBytes)) flush()
        into += item
        bytes += size
    }

    records.forEach { add(json.encodeToString(UploadRecord.serializer(), it), recs) }
    deleted.forEach { add(json.encodeToString(DeletedRecord.serializer(), it), dels) }
    flush()
    return out
}
