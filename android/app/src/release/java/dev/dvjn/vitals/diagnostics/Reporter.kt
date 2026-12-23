package dev.dvjn.vitals.diagnostics

import dev.dvjn.vitals.AppContainer

/** Release builds send no reports. */
object Reporter {
    @Suppress("UNUSED_PARAMETER")
    fun install(container: AppContainer) = Unit

    @Suppress("UNUSED_PARAMETER")
    fun error(error: Throwable, where: String) = Unit

    @Suppress("UNUSED_PARAMETER")
    fun log(message: String, where: String) = Unit
}
