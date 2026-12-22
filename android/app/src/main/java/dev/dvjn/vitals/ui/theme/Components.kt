package dev.dvjn.vitals.ui.theme

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlin.math.tan

val ControlShape = RoundedCornerShape(4.dp)
val CardShape = RoundedCornerShape(6.dp)

/** A box skewed like the web's `slant` (skewX(-12deg)), for the primary button. */
object SlantShape : Shape {
    private val skew = tan(Math.toRadians(12.0)).toFloat()

    override fun createOutline(size: Size, layoutDirection: LayoutDirection, density: Density): Outline {
        val dx = size.height * skew / 2
        return Outline.Generic(
            Path().apply {
                moveTo(dx, 0f)
                lineTo(size.width + dx, 0f)
                lineTo(size.width - dx, size.height)
                lineTo(-dx, size.height)
                close()
            },
        )
    }
}

/** The app's mark: the triangle outline of the web app's favicon. */
@Composable
fun Mark(modifier: Modifier = Modifier, size: Dp = 24.dp, color: Color = Vitals.colors.mark) {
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

@Composable
fun DisplayText(text: String, modifier: Modifier = Modifier, size: Int = 28, color: Color = Vitals.colors.fg) {
    Text(text.uppercase(), modifier, style = Display.copy(fontSize = size.sp), color = color)
}

@Composable
fun LabelText(text: String, modifier: Modifier = Modifier, color: Color = Vitals.colors.mute) {
    Text(text.uppercase(), modifier, style = Label, color = color)
}

@Composable
fun BodyText(text: String, modifier: Modifier = Modifier, color: Color = Vitals.colors.fg, style: TextStyle = Body) {
    Text(text, modifier, style = style, color = color)
}

/** The page's one filled, slanted button. */
@Composable
fun PrimaryButton(text: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true) {
    val c = Vitals.colors
    Box(
        modifier
            .padding(horizontal = 6.dp)
            .heightIn(min = 40.dp)
            .alpha(if (enabled) 1f else 0.5f)
            .background(c.accent, SlantShape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = 20.dp, vertical = 10.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(text.uppercase(), style = Display.copy(fontSize = 18.sp), color = c.onAccent)
    }
}

/** A quieter button: a soft fill with tight corners. */
@Composable
fun SecondaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    color: Color = Vitals.colors.fg,
) {
    val c = Vitals.colors
    Box(
        modifier
            .heightIn(min = 40.dp)
            .alpha(if (enabled) 1f else 0.5f)
            .background(c.soft, ControlShape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 10.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(text.uppercase(), style = Display.copy(fontSize = 16.sp), color = color)
    }
}

/** A content surface over the page's background. */
@Composable
fun VCard(modifier: Modifier = Modifier, accent: Boolean = false, content: @Composable ColumnScope.() -> Unit) {
    val c = Vitals.colors
    Column(
        modifier
            .fillMaxWidth()
            .background(if (accent) c.accent else c.card, CardShape)
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
        content = content,
    )
}

/** A label and its value on one row. */
@Composable
fun FieldRow(label: String, value: String, valueColor: Color = Vitals.colors.fg) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
        LabelText(label)
        BodyText(value, color = valueColor)
    }
}
