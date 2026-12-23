package dev.dvjn.vitals.diagnostics

import android.util.Log
import java.time.Instant

/**
 * The latest steps the app took, newest last, kept in memory for diagnostic
 * reports and written to Logcat as `Vitals`.
 */
object Breadcrumbs {
    private const val MAX = 200
    private val crumbs = ArrayDeque<String>(MAX)

    fun add(message: String) {
        val line = "${Instant.now()} $message"
        synchronized(crumbs) {
            if (crumbs.size == MAX) crumbs.removeFirst()
            crumbs.addLast(line)
        }
        runCatching { Log.i("Vitals", message) }
    }

    fun snapshot(): List<String> = synchronized(crumbs) { crumbs.toList() }
}
