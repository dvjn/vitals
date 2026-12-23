package dev.dvjn.vitals.sync

import androidx.health.connect.client.records.HeartRateRecord
import androidx.health.connect.client.records.StepsRecord
import androidx.health.connect.client.records.WeightRecord
import dev.dvjn.vitals.api.BatchResult
import dev.dvjn.vitals.api.DeletedRecord
import dev.dvjn.vitals.api.UploadRecord
import dev.dvjn.vitals.api.json
import dev.dvjn.vitals.health.RecordType
import java.io.File
import java.io.IOException
import java.time.Duration
import java.time.Instant
import java.time.ZoneOffset
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class RecordSyncTest {
    private val steps = RecordType("steps", "Steps", StepsRecord::class)
    private val heart = RecordType("heart_rate", "Heart rate", HeartRateRecord::class)
    private val weight = RecordType("weight", "Weight", WeightRecord::class)

    // A Wednesday; its week began on Monday 1 June.
    private val now = Instant.parse("2026-06-03T12:00:00Z")
    private val file = File.createTempFile("sync-state", ".json")

    @After
    fun cleanUp() {
        file.delete()
    }

    /** Hourly records of each kind over its days before [now], newest first, read [pageSize] at a time. */
    private class FakeSource(days: Map<String, Int>, now: Instant, private val pageSize: Int = 50) : HealthSource {
        val all: Map<String, List<UploadRecord>> = days.mapValues { (kind, d) ->
            (0 until d * 24).map { h ->
                UploadRecord(kind, "$kind-$h", now.minus(Duration.ofHours(h + 1L)).toString(), buildJsonObject { })
            }
        }

        /** Each read of history that started: the kind and the span asked for. */
        val reads = mutableListOf<Triple<String, Instant, Instant?>>()
        var changes = ChangesPage(emptySequence(), emptyList(), "t-2", hasMore = false, tokenExpired = false)

        fun ids(kind: String) = all.getValue(kind).map { it.id }

        override suspend fun changesToken(type: RecordType) = "t-1"

        override suspend fun oldest(type: RecordType): Instant? =
            all[type.kind]?.lastOrNull()?.let { Instant.parse(it.recordedAt) }

        override suspend fun history(type: RecordType, before: Instant, floor: Instant?, pageToken: String?): RecordPage {
            if (pageToken == null) reads += Triple(type.kind, before, floor)
            val matching = all[type.kind].orEmpty().filter {
                val at = Instant.parse(it.recordedAt)
                at.isBefore(before) && (floor == null || !at.isBefore(floor))
            }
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

    private fun sync(source: HealthSource, server: FakeServer, store: SyncStateStore, onProgress: (SyncProgress) -> Unit = {}) =
        RecordSync(source, server::send, store, now = { now }, zone = ZoneOffset.UTC, sleep = {}, maxItems = 100, onProgress = onProgress)

    private fun week(id: String, source: FakeSource): Instant {
        val record = source.all.values.flatten().first { it.id == id }
        return HistoryPlan.weekOf(Instant.parse(record.recordedAt), ZoneOffset.UTC).start
    }

    @Test
    fun `history goes a week at a time, newest first, every type within a week`() = runTest {
        val source = FakeSource(mapOf("steps" to 30, "heart_rate" to 30), now)
        val server = FakeServer()
        val store = SyncStateStore(file)
        val shown = mutableListOf<SyncProgress>()

        sync(source, server, store) { shown += it }.run(listOf(heart, steps))

        assertEquals((source.ids("steps") + source.ids("heart_rate")).toSet(), server.ids.toSet())
        assertEquals(2 * 720, server.ids.size)
        // No record of an older week is sent before one of a newer week, whatever its type.
        val weeks = server.ids.map { week(it, source) }
        assertEquals(weeks.sortedDescending(), weeks)
        // Within a week the types go in their order.
        assertEquals(listOf("heart_rate", "steps"), source.reads.take(2).map { it.first })
        assertEquals("Jun 1–7", shown.first().week)
        assertEquals(listOf(1 to 2, 2 to 2), shown.filter { it.week == "Jun 1–7" }.map { it.step to it.steps }.distinct())

        for (kind in listOf("steps", "heart_rate")) {
            val k = store.kind(kind)
            assertEquals("t-2", k.changesToken)
            assertTrue(k.exhausted)
            assertNull(k.historyBefore)
            assertEquals(720L, k.recordsSent)
        }
        assertNull(store.state.value.historyThrough)
    }

    @Test
    fun `a run that fails resumes in the week it stopped in, not from the newest`() = runTest {
        val source = FakeSource(mapOf("steps" to 30), now)
        val server = FakeServer(failAfter = 3)
        val store = SyncStateStore(file)

        assertTrue(runCatching { sync(source, server, store).run(listOf(steps)) }.isFailure)
        // Two weeks went through whole (60 and 168 records, three batches); the third stopped at its first batch.
        assertEquals(60 + 168, server.ids.size)
        val saved = Instant.parse(store.kind("steps").historyBefore!!)
        assertEquals(Instant.parse("2026-05-25T00:00:00Z"), saved)
        assertEquals("2026-05-25T00:00:00Z", store.state.value.historyThrough)
        assertFalse(store.kind("steps").exhausted)

        // As after the app was killed: a new store reads the saved state.
        source.reads.clear()
        sync(source, server, SyncStateStore(file)).run(listOf(steps))

        // The first read is of the week it stopped in; the newer weeks aren't read again.
        assertEquals(Triple("steps", saved, Instant.parse("2026-05-18T00:00:00Z")), source.reads.first())
        assertEquals(source.ids("steps").toSet(), server.ids.toSet())
        assertEquals(720, server.ids.size)
        assertEquals("t-2", SyncStateStore(file).kind("steps").changesToken)
    }

    @Test
    fun `a run that stops inside a week sends a day of it again, and no more`() = runTest {
        val source = FakeSource(mapOf("steps" to 30), now)
        val server = FakeServer(failAfter = 2)
        val store = SyncStateStore(file)

        assertTrue(runCatching { sync(source, server, store).run(listOf(steps)) }.isFailure)
        // The first week's 60 records, then one batch of 100 of the second week's 168.
        assertEquals(160, server.ids.size)
        val saved = Instant.parse(store.kind("steps").historyBefore!!)
        assertEquals(Instant.parse(source.all.getValue("steps")[159].recordedAt), saved)

        source.reads.clear()
        sync(source, server, SyncStateStore(file)).run(listOf(steps))

        assertEquals(saved.plus(Duration.ofDays(1)), source.reads.first().second)
        assertEquals(source.ids("steps").toSet(), server.ids.toSet())
        assertEquals(720 + 24, server.ids.size)
    }

    @Test
    fun `a type is no longer read once its history is exhausted`() = runTest {
        // Weight has no records; steps has ten days; heart rate has six weeks.
        val source = FakeSource(mapOf("steps" to 10, "heart_rate" to 42), now)
        val server = FakeServer()
        val store = SyncStateStore(file)

        sync(source, server, store).run(listOf(heart, steps, weight))

        assertTrue(source.reads.none { it.first == "weight" })
        assertTrue(store.kind("weight").exhausted)
        // Ten days before Wednesday 3 June reach into the week of 18 May: three weeks read, then no more.
        assertEquals(3, source.reads.count { it.first == "steps" })
        assertEquals(Instant.parse(source.all.getValue("steps").last().recordedAt), source.reads.last { it.first == "steps" }.third)
        assertEquals(7, source.reads.count { it.first == "heart_rate" })
        assertEquals(240L, store.kind("steps").recordsSent)
        assertEquals(1008L, store.kind("heart_rate").recordsSent)
        assertTrue(store.kind("steps").exhausted && store.kind("heart_rate").exhausted)
    }

    @Test
    fun `progress saved type by type carries over - what was sent isn't sent again and nothing is skipped`() = runTest {
        val source = FakeSource(mapOf("steps" to 30, "heart_rate" to 30), now)
        val server = FakeServer()
        val store = SyncStateStore(file)
        // As the earlier scheme left it: heart rate sent back to 20 May, with its token taken and no floor; steps not begun.
        val reached = Instant.parse("2026-05-20T06:00:00Z")
        store.updateKind("heart_rate") { it.copy(pendingToken = "t-0", historyBefore = reached.toString(), recordsSent = 342) }

        sync(source, server, store).run(listOf(heart, steps))

        val heartSent = server.ids.filter { it.startsWith("heart_rate") }
        val expected = source.all.getValue("heart_rate").filter { Instant.parse(it.recordedAt).isBefore(reached.plus(Duration.ofDays(1))) }
        // Everything from a day after where it had got to, back to the oldest: none newer, none missing.
        assertEquals(expected.map { it.id }, heartSent)
        assertEquals(source.ids("steps"), server.ids.filter { it.startsWith("steps") })
        // Heart rate's first read is of the week it had reached, not of the newest.
        assertEquals(Instant.parse("2026-05-21T06:00:00Z"), source.reads.first { it.first == "heart_rate" }.second)
        // The token taken before its history began is the one its changes start from.
        assertEquals("t-2", store.kind("heart_rate").changesToken)
        assertEquals(342L + expected.size, store.kind("heart_rate").recordsSent)
    }

    @Test
    fun `a type that fails doesn't stop the others`() = runTest {
        val source = object : HealthSource by FakeSource(mapOf("steps" to 10, "heart_rate" to 10), now) {
            override suspend fun oldest(type: RecordType): Instant? =
                if (type.kind == "heart_rate") throw IOException("Health Connect is busy") else now.minus(Duration.ofDays(10))
        }
        val server = FakeServer()
        val store = SyncStateStore(file)
        val failures = mutableListOf<String>()

        sync(source, server, store).run(listOf(heart, steps)) { type, _ -> failures += type.kind }

        assertEquals(listOf("heart_rate"), failures)
        assertEquals(240, server.ids.size)
        assertTrue(store.kind("steps").exhausted)
        assertFalse(store.kind("heart_rate").exhausted)
    }

    @Test
    fun `changes move the token on only once they are sent`() = runTest {
        val source = FakeSource(mapOf("steps" to 1), now)
        val server = FakeServer()
        val store = SyncStateStore(file)
        sync(source, server, store).run(listOf(steps))

        source.changes = ChangesPage(
            sequenceOf(source.all.getValue("steps")[0]), listOf(DeletedRecord("steps", "r-5")), "t-3", hasMore = false, tokenExpired = false,
        )
        val failing = RecordSync(source, { throw IOException("offline") }, store, now = { now }, zone = ZoneOffset.UTC, sleep = {})
        assertTrue(runCatching { failing.run(listOf(steps)) }.isFailure)
        assertEquals("t-2", store.kind("steps").changesToken)

        sync(source, server, store).run(listOf(steps))
        assertEquals("t-3", store.kind("steps").changesToken)
        assertEquals(listOf("r-5"), server.deleted)
    }

    @Test
    fun `an expired changes token sends history again from a day before the last sync`() = runTest {
        val source = FakeSource(mapOf("steps" to 30), now)
        val server = FakeServer()
        val store = SyncStateStore(file)
        sync(source, server, store).run(listOf(steps))
        val sent = server.ids.size

        var expired = true
        val expiring = object : HealthSource by source {
            override suspend fun changes(type: RecordType, token: String): ChangesPage =
                if (expired) ChangesPage(emptySequence(), emptyList(), "", hasMore = false, tokenExpired = true).also { expired = false }
                else source.changes(type, token)
        }
        source.reads.clear()
        sync(expiring, server, store).run(listOf(steps))

        // One read, of the day before the last sync, and the token is new.
        assertEquals(listOf(Triple("steps", now.plus(Duration.ofDays(1)), now.minus(Duration.ofDays(1)) as Instant?)), source.reads.toList())
        assertEquals(sent + 24, server.ids.size)
        assertEquals("t-2", store.kind("steps").changesToken)
    }
}
