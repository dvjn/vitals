package dev.dvjn.vitals.ui.theme

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ListItemColors
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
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
 * of a Material button. Given to the screen's main action only.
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

/** List items inside a [GroupCard] take the card's colour. */
@Composable
fun groupItemColors(): ListItemColors = ListItemDefaults.colors(containerColor = Color.Transparent)
