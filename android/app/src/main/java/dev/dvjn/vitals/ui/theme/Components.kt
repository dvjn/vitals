package dev.dvjn.vitals.ui.theme

import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.geometry.toRect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathOperation
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlin.math.tan

val ControlShape = RoundedCornerShape(4.dp)
val CardShape = RoundedCornerShape(6.dp)
private val BadgeShape = RoundedCornerShape(3.dp)

/** The lean of the web's `slant` (skewX(-12deg)), as width per height. */
private val SKEW = tan(Math.toRadians(12.0)).toFloat()

/** A parallelogram leaning like the web's `slant`, inside its bounds: primary buttons and the selected segment. */
object SlantShape : Shape {
    override fun createOutline(size: Size, layoutDirection: LayoutDirection, density: Density): Outline {
        val dx = size.height * SKEW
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

/** A card with its bottom corner cut away, like the web's `cut-corner`: the one card that leads a screen. */
object LeadShape : Shape {
    override fun createOutline(size: Size, layoutDirection: LayoutDirection, density: Density): Outline {
        val r = with(density) { 6.dp.toPx() }
        val cut = with(density) { 22.dp.toPx() }
        val card = Path().apply { addRoundRect(RoundRect(size.toRect(), CornerRadius(r))) }
        val clip = Path().apply {
            moveTo(0f, 0f)
            lineTo(size.width, 0f)
            lineTo(size.width, size.height - cut)
            lineTo(size.width - cut, size.height)
            lineTo(0f, size.height)
            close()
        }
        return Outline.Generic(Path.combine(PathOperation.Intersect, card, clip))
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
fun DisplayText(
    text: String,
    modifier: Modifier = Modifier,
    size: Int = 28,
    color: Color = Vitals.colors.fg,
    maxLines: Int = Int.MAX_VALUE,
) {
    Text(
        text.uppercase(),
        modifier,
        style = Display.copy(fontSize = size.sp),
        color = color,
        maxLines = maxLines,
        overflow = TextOverflow.Ellipsis,
    )
}

@Composable
fun LabelText(text: String, modifier: Modifier = Modifier, color: Color = Vitals.colors.mute) {
    Text(text.uppercase(), modifier, style = Label, color = color)
}

@Composable
fun BodyText(
    text: String,
    modifier: Modifier = Modifier,
    color: Color = Vitals.colors.fg,
    style: TextStyle = Body,
    textAlign: TextAlign? = null,
) {
    Text(text, modifier, style = style, color = color, textAlign = textAlign)
}

/** The label over a group of cards. */
@Composable
fun SectionLabel(text: String, modifier: Modifier = Modifier) {
    LabelText(text, modifier.padding(top = 12.dp, start = 4.dp).semantics { heading() })
}

/**
 * The screen's one filled, slanted button. On the volt lead card it inverts
 * ([inverse]): near-black with volt text.
 */
@Composable
fun PrimaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    inverse: Boolean = false,
) {
    val c = Vitals.colors
    val haptics = LocalHapticFeedback.current
    Box(
        modifier
            .heightIn(min = 48.dp)
            .alpha(if (enabled) 1f else 0.5f)
            .clip(SlantShape)
            .background(if (inverse) c.onAccent else c.accent)
            .clickable(enabled = enabled, role = Role.Button) {
                haptics.performHapticFeedback(HapticFeedbackType.Confirm)
                onClick()
            }
            .padding(horizontal = 28.dp, vertical = 12.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(text.uppercase(), style = Display.copy(fontSize = 20.sp), color = if (inverse) c.accent else c.onAccent)
    }
}

/** A quieter button: an outline with tight corners. */
@Composable
fun SecondaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    color: Color = Vitals.colors.fg,
) {
    Box(
        modifier
            .heightIn(min = 48.dp)
            .alpha(if (enabled) 1f else 0.5f)
            .clip(ControlShape)
            .border(1.5.dp, color.copy(alpha = 0.6f), ControlShape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = 18.dp, vertical = 12.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(text.uppercase(), style = Display.copy(fontSize = 18.sp), color = color)
    }
}

/** A content surface over the screen's background. */
@Composable
fun VCard(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Column(
        modifier
            .fillMaxWidth()
            .background(Vitals.colors.card, CardShape)
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
        content = content,
    )
}

/** The volt card with a cut corner that leads the main screen. */
@Composable
fun LeadCard(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Column(
        modifier
            .fillMaxWidth()
            .background(Vitals.colors.accent, LeadShape)
            .padding(start = 20.dp, top = 20.dp, end = 20.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
        content = content,
    )
}

/** A hairline between rows. */
@Composable
fun Rule(modifier: Modifier = Modifier) {
    Box(modifier.fillMaxWidth().height(1.dp).background(Vitals.colors.line))
}

/** A label and its value on one row; the value wraps under large fonts. */
@Composable
fun FieldRow(label: String, value: String, valueColor: Color = Vitals.colors.fg) {
    Row(
        Modifier.fillMaxWidth().semantics(mergeDescendants = true) {},
        horizontalArrangement = Arrangement.spacedBy(16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        LabelText(label)
        BodyText(value, Modifier.weight(1f), color = valueColor, textAlign = TextAlign.End)
    }
}

enum class Tone { Accent, Quiet, Danger }

/** A state in a word: a small block of condensed capitals. */
@Composable
fun Badge(text: String, tone: Tone = Tone.Accent, modifier: Modifier = Modifier) {
    val c = Vitals.colors
    val (fill, ink) = when (tone) {
        Tone.Accent -> c.accent to c.onAccent
        Tone.Quiet -> c.soft to c.mute
        Tone.Danger -> c.danger.copy(alpha = 0.14f) to c.danger
    }
    Text(
        text.uppercase(),
        modifier.background(fill, BadgeShape).padding(horizontal = 6.dp, vertical = 2.dp),
        style = Display.copy(fontSize = 13.sp),
        color = ink,
        maxLines = 1,
    )
}

/** One choice of a few, the chosen one on a slanted volt block, as on the web. */
@Composable
fun <T> Segmented(options: List<Pair<T, String>>, selected: T, onSelect: (T) -> Unit, modifier: Modifier = Modifier) {
    val c = Vitals.colors
    val haptics = LocalHapticFeedback.current
    Row(
        modifier
            .fillMaxWidth()
            .background(c.soft, ControlShape)
            .padding(4.dp)
            .height(IntrinsicSize.Min)
            .selectableGroup(),
    ) {
        options.forEach { (value, label) ->
            val on = value == selected
            Box(
                Modifier
                    .weight(1f)
                    .fillMaxHeight()
                    .heightIn(min = 44.dp)
                    .clip(SlantShape)
                    .background(if (on) c.accent else Color.Transparent)
                    .selectable(selected = on, role = Role.RadioButton) {
                        if (!on) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
                        onSelect(value)
                    }
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    label.uppercase(),
                    style = Display.copy(fontSize = 17.sp),
                    color = if (on) c.onAccent else c.mute,
                    textAlign = TextAlign.Center,
                )
            }
        }
    }
}

enum class Tick { Done, Current, Pending }

/** Progress as a row of slanted ticks, one per step; the current one pulses. */
@Composable
fun TickBar(ticks: List<Tick>, color: Color, modifier: Modifier = Modifier) {
    val pulse by rememberInfiniteTransition(label = "tick").animateFloat(
        initialValue = 1f,
        targetValue = 0.35f,
        animationSpec = infiniteRepeatable(tween(700), RepeatMode.Reverse),
        label = "pulse",
    )
    val done = ticks.count { it == Tick.Done }
    Canvas(
        modifier
            .fillMaxWidth()
            .height(12.dp)
            .semantics {
                progressBarRangeInfo = ProgressBarRangeInfo(done.toFloat(), 0f..ticks.size.toFloat().coerceAtLeast(1f))
            },
    ) {
        if (ticks.isEmpty()) return@Canvas
        val dx = size.height * SKEW
        val gap = 3.dp.toPx()
        val w = (size.width - dx - gap * (ticks.size - 1)) / ticks.size
        ticks.forEachIndexed { i, tick ->
            val x = i * (w + gap)
            val path = Path().apply {
                moveTo(x + dx, 0f)
                lineTo(x + dx + w, 0f)
                lineTo(x + w, size.height)
                lineTo(x, size.height)
                close()
            }
            drawPath(
                path,
                color,
                alpha = when (tick) {
                    Tick.Done -> 1f
                    Tick.Current -> pulse
                    Tick.Pending -> 0.18f
                },
            )
        }
    }
}

/**
 * The bar over every screen, drawn under the status bar: the brand on the main
 * screen, else a back arrow and the screen's title, over the web header's rule.
 */
@Composable
fun TopBar(title: String?, onBack: (() -> Unit)? = null, actions: @Composable RowScope.() -> Unit = {}) {
    val c = Vitals.colors
    Column(
        Modifier
            .fillMaxWidth()
            .background(c.bg)
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal)),
    ) {
        Row(
            Modifier.fillMaxWidth().heightIn(min = 56.dp).padding(start = if (onBack != null) 4.dp else 16.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (onBack != null) {
                IconAction("Back", onBack) { backArrow(it) }
                Spacer(Modifier.width(4.dp))
            }
            if (title == null) {
                Mark(size = 22.dp)
                Spacer(Modifier.width(10.dp))
                DisplayText("Vitals", Modifier.weight(1f), size = 24, maxLines = 1)
            } else {
                DisplayText(title, Modifier.weight(1f).semantics { heading() }, size = 24, maxLines = 1)
            }
            actions()
        }
        Box(Modifier.padding(horizontal = 16.dp).fillMaxWidth().height(2.dp).background(c.fg))
    }
}

/** A 48dp icon button; [draw] paints on a 24-unit grid in the given colour. */
@Composable
fun IconAction(description: String, onClick: () -> Unit, draw: DrawScope.(Color) -> Unit) {
    val color = Vitals.colors.fg
    val rtl = LocalLayoutDirection.current == LayoutDirection.Rtl
    Box(
        Modifier
            .size(48.dp)
            .clip(ControlShape)
            .clickable(role = Role.Button, onClick = onClick)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        Canvas(Modifier.size(24.dp)) {
            scale(if (rtl) -1f else 1f, 1f) { scale(size.width / 24f, pivot = Offset.Zero) { draw(color) } }
        }
    }
}

private val IconStroke = Stroke(width = 2f, cap = StrokeCap.Square, join = StrokeJoin.Miter)

fun DrawScope.backArrow(color: Color) {
    drawLine(color, Offset(5f, 12f), Offset(19f, 12f), strokeWidth = 2f, cap = StrokeCap.Square)
    drawPath(Path().apply { moveTo(11f, 6f); lineTo(5f, 12f); lineTo(11f, 18f) }, color, style = IconStroke)
}

/** Three sliders: settings. */
fun DrawScope.sliders(color: Color) {
    listOf(6f to 14f, 12f to 6f, 18f to 15f).forEach { (y, knob) ->
        drawLine(color, Offset(3f, y), Offset(21f, y), strokeWidth = 2f, cap = StrokeCap.Square)
        drawRect(color, Offset(knob, y - 3f), Size(4f, 6f))
    }
}

/** A chevron pointing onward, for rows that open a screen. */
@Composable
fun Chevron(modifier: Modifier = Modifier, color: Color = Vitals.colors.mute) {
    val rtl = LocalLayoutDirection.current == LayoutDirection.Rtl
    Canvas(modifier.size(20.dp)) {
        scale(if (rtl) -1f else 1f, 1f) {
            scale(size.width / 24f, pivot = Offset.Zero) {
                drawPath(Path().apply { moveTo(9f, 5f); lineTo(16f, 12f); lineTo(9f, 19f) }, color, style = IconStroke)
            }
        }
    }
}
