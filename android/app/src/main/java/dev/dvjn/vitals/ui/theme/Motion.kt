package dev.dvjn.vitals.ui.theme

import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.FastOutLinearInEasing
import androidx.compose.animation.core.LinearOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp

/**
 * Material's shared axis along X, the transition Android's own apps use to
 * step into a screen and back out: both screens move 30dp along the axis, the
 * one leaving fades out before the one arriving fades in, so their text never
 * overlaps. [forward] is stepping in; back runs the other way.
 */
object SharedAxis {
    private const val DURATION = 300
    private const val FADE_OUT = 90
    private val Emphasized = CubicBezierEasing(0.2f, 0f, 0f, 1f)

    private fun Density.shift(forward: Boolean) = 30.dp.roundToPx() * if (forward) 1 else -1

    fun enter(density: Density, forward: Boolean): EnterTransition =
        slideInHorizontally(tween(DURATION, easing = Emphasized)) { density.shift(forward) } +
            fadeIn(tween(DURATION - FADE_OUT, delayMillis = FADE_OUT, easing = LinearOutSlowInEasing))

    fun exit(density: Density, forward: Boolean): ExitTransition =
        slideOutHorizontally(tween(DURATION, easing = Emphasized)) { -density.shift(forward) } +
            fadeOut(tween(FADE_OUT, easing = FastOutLinearInEasing))
}
