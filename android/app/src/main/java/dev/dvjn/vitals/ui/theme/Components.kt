package dev.dvjn.vitals.ui.theme

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonColors
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ListItemColors
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import kotlin.math.tan

/**
 * The app's one shape of its own: the lean of the web's buttons, as the shape
 * of a Material button. Given to the screen's main action only, through [PrimaryButton].
 */
object LeanShape : Shape {
    private val skew = tan(Math.toRadians(10.0)).toFloat()

    override fun createOutline(size: Size, layoutDirection: LayoutDirection, density: Density): Outline {
        val dx = size.height * skew
        return Outline.Generic(
            Path().apply {
                moveTo(dx, 0f)
                lineTo(size.width, 0f)
                lineTo(size.width - dx, size.height)
                lineTo(0f, size.height)
                close()
            },
        )
    }
}

/** The app's mark: the triangle outline of the web app's favicon. */
@Composable
fun Mark(modifier: Modifier = Modifier, size: Dp = 24.dp, color: Color = MaterialTheme.colorScheme.accent) {
    Canvas(modifier.size(size)) {
        val s = this.size.width / 16f
        val path = Path().apply {
            moveTo(8f * s, 2f * s)
            lineTo(14.5f * s, 14f * s)
            lineTo(1.5f * s, 14f * s)
            close()
        }
        drawPath(path, color, style = Stroke(width = 1.75f * s, join = StrokeJoin.Round))
    }
}

/** The title over a group, as system settings have it. */
@Composable
fun SectionTitle(text: String, modifier: Modifier = Modifier) {
    Text(
        text,
        modifier.padding(start = 16.dp, top = 16.dp, end = 16.dp, bottom = 8.dp).semantics { heading() },
        style = MaterialTheme.typography.titleSmall,
        color = MaterialTheme.colorScheme.accent,
    )
}

/** A card a step off the background, for a group of list items or a block of text. */
@Composable
fun GroupCard(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Card(
        modifier.fillMaxWidth(),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
    ) {
        Column(content = content)
    }
}

/** The screen's one filled button, its main action, in the app's leaning shape. */
@Composable
fun PrimaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    colors: ButtonColors = ButtonDefaults.buttonColors(),
) {
    Button(onClick = onClick, modifier = modifier, enabled = enabled, shape = LeanShape, colors = colors) { Text(text) }
}

/**
 * A quiet action beside or under the main one. Its text is [accent], as volt
 * itself can't be read on the light background.
 */
@Composable
fun QuietButton(text: String, onClick: () -> Unit, color: Color = MaterialTheme.colorScheme.accent) {
    TextButton(onClick = onClick, colors = ButtonDefaults.textButtonColors(contentColor = color)) { Text(text) }
}

/** How a status reads: all well, something to do, or neither. */
enum class Tone { Good, Bad, Neutral }

/** A status in a list item's supporting line, in its tone's colour. */
@Composable
fun StatusText(text: String, tone: Tone) {
    val scheme = MaterialTheme.colorScheme
    Text(
        text,
        color = when (tone) {
            Tone.Good -> scheme.accent
            Tone.Bad -> scheme.error
            Tone.Neutral -> scheme.onSurfaceVariant
        },
    )
}

/** List items inside a [GroupCard] take the card's colour. */
@Composable
fun groupItemColors(): ListItemColors = ListItemDefaults.colors(containerColor = Color.Transparent)
