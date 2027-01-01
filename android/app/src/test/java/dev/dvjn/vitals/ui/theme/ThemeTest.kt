package dev.dvjn.vitals.ui.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import org.junit.Assert.assertTrue
import org.junit.Test

class ThemeTest {
    private fun contrast(a: Color, b: Color): Float {
        val (dark, light) = listOf(a.luminance(), b.luminance()).sorted()
        return (light + 0.05f) / (dark + 0.05f)
    }

    private fun check(name: String, scheme: ColorScheme) = with(scheme) {
        val text = mapOf(
            "onPrimary" to (onPrimary to primary),
            "onPrimaryContainer" to (onPrimaryContainer to primaryContainer),
            "onSecondaryContainer" to (onSecondaryContainer to secondaryContainer),
            "onErrorContainer" to (onErrorContainer to errorContainer),
            "onError" to (onError to error),
            "inverseOnSurface" to (inverseOnSurface to inverseSurface),
            "inversePrimary" to (inversePrimary to inverseSurface),
            "error on surface" to (error to surface),
            "error on a dialog" to (error to surfaceContainerHigh),
        ) + listOf(surface, surfaceContainerLow, surfaceContainer, surfaceContainerHigh, surfaceContainerHighest).flatMapIndexed { i, on ->
            listOf(
                "onSurface on container $i" to (onSurface to on),
                "onSurfaceVariant on container $i" to (onSurfaceVariant to on),
                "primary on container $i" to (primary to on),
            )
        }
        text.forEach { (role, pair) ->
            val ratio = contrast(pair.first, pair.second)
            assertTrue("$name: $role is $ratio", ratio >= 4.5f)
        }
        val edge = contrast(outline, surface)
        assertTrue("$name: outline is $edge", edge >= 3f)
    }

    @Test
    fun textIsReadableInLightAndDark() {
        check("light", Light)
        check("dark", Dark)
    }
}
