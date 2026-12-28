package dev.dvjn.vitals

import android.app.Application
import dev.dvjn.vitals.diagnostics.Reporter

class VitalsApp : Application() {
    lateinit var container: AppContainer
        private set

    override fun onCreate() {
        super.onCreate()
        container = AppContainer(this)
        Reporter.install(container)
        container.reportInterruptedSync()
    }
}
