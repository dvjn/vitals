package dev.dvjn.vitals.sync

import dev.dvjn.vitals.api.BatchResult
import dev.dvjn.vitals.api.DeletedRecord
import dev.dvjn.vitals.api.UploadRecord
import dev.dvjn.vitals.api.json
import dev.dvjn.vitals.health.RecordType
import java.io.File
import java.io.IOException
import java.time.Duration
import java.time.Instant
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class TypeSyncTest {
    private val type = RecordType("steps", "Steps", androidx.health.connect.client.records.StepsRecord::class)
    private val now = Instant.parse("2026-06-01T00:00:00Z")
    private val file = File.createTempFile("sync-state", ".json")

    @After
    fun cleanUp() {
        file.delete()
    }

    /** Hourly records over [days] days before [now], newest first, read [pageSize] at a time. */
    private class FakeSource(days: Int, now: Instant, private val pageSize: Int = 50) : HealthSource {
        val all = (0 until days * 24).map { h ->
            val at = now.minus(Duration.ofHours(h + 1L))
            UploadRecord("steps", "r-$h", at.toString(), buildJsonObject { })
        }
        val reads = mutableListOf<Instant>()
        var changes = ChangesPage(emptySequence(), emptyList(), "t-2", hasMore = false, tokenExpired = false)

        override suspend fun changesToken(type: RecordType) = "t-1"

        override suspend fun history(type: RecordType, before: Instant, floor: Instant?, pageToken: String?): RecordPage {
            if (pageToken == null) reads += before
            val matching = all.filter { Instant.parse(it.recordedAt).isBefore(before) && (floor == null || !Instant.parse(it.recordedAt).isBefore(floor)) }
            val from = pageToken?.toInt() ?: 0
            val page = matching.drop(from).take(pageSize)
            val next = (from + pageSize).takeIf { it < matching.size }?.toString()
            return RecordPage(page.asSequence(), page.size, next)
        }

        override suspend fun changes(type: RecordType, token: String) = changes
    }

    /** Takes batches, remembering the IDs, and fails once after [failAfter] batches. */
    private class FakeServer(var failAfter: Int = Int.MAX_VALUE) {
        val ids = mutableListOf<String>()
        val deleted = mutableListOf<String>()
        var batches = 0

        suspend fun send(body: ByteArray): BatchResult {
            if (batches == failAfter) {
                failAfter = Int.MAX_VALUE
                throw IllegalStateException("the phone ran out of patience")
            }
            batches++
            val o = json.parseToJsonElement(body.decodeToString()).jsonObject
            o["records"]!!.jsonArray.forEach { ids += it.jsonObject["id"]!!.jsonPrimitive.content }
            o["deleted"]!!.jsonArray.forEach { deleted += it.jsonObject["id"]!!.jsonPrimitive.content }
            return BatchResult(created = o["records"]!!.jsonArray.size.toLong())
        }
    }

    private fun sync(source: HealthSource, server: FakeServer, store: SyncStateStore) =
        TypeSync(source, server::send, store, now = { now }, sleep = {}, maxItems = 100)

    @Test
    fun `history is sent newest first in capped batches, then the changes token is kept`() = runTest {
        val source = FakeSource(days = 30, now = now)
        val server = FakeServer()
        val store = SyncStateStore(file)

        sync(source, server, store).sync(type)

        assertEquals(source.all.map { it.id }, server.ids)
        assertEquals(720 / 100 + 1, server.batches)
        val k = store.kind("steps")
        assertEquals("t-2", k.changesToken)
        assertEquals(null, k.historyBefore)
        assertEquals(720L, k.recordsSent)
    }

    @Test
    fun `a sync that fails resumes from the last batch sent, not from the start`() = runTest {
        val source = FakeSource(days = 30, now = now)
        val server = FakeServer(failAfter = 3)
        val store = SyncStateStore(file)

        val failed = runCatching { sync(source, server, store).sync(type) }
        assertTrue(failed.isFailure)
        val saved = Instant.parse(store.kind("steps").historyBefore!!)
        assertEquals(Instant.parse(source.all[299].recordedAt), saved)
        assertEquals(null, store.kind("steps").changesToken)

        // As after the app was killed: a new store reads the saved state.
        sync(source, server, SyncStateStore(file)).sync(type)

        assertEquals(saved.plus(Duration.ofDays(1)), source.reads.last())
        assertEquals(source.all.map { it.id }.toSet(), server.ids.toSet())
        // Only the day before the saved point is sent again.
        assertEquals(720 + 24, server.ids.size)
        assertEquals("t-2", SyncStateStore(file).kind("steps").changesToken)
    }

    @Test
    fun `changes move the token on only once they are sent`() = runTest {
        val source = FakeSource(days = 1, now = now)
        val server = FakeServer()
        val store = SyncStateStore(file)
        sync(source, server, store).sync(type)

        source.changes = ChangesPage(
            sequenceOf(source.all[0]), listOf(DeletedRecord("steps", "r-5")), "t-3", hasMore = false, tokenExpired = false,
        )
        val failing = TypeSync(source, { throw IOException("offline") }, store, now = { now }, sleep = {})
        assertTrue(runCatching { failing.sync(type) }.isFailure)
        assertEquals("t-2", store.kind("steps").changesToken)

        sync(source, server, store).sync(type)
        assertEquals("t-3", store.kind("steps").changesToken)
        assertEquals(listOf("r-5"), server.deleted)
    }
}
