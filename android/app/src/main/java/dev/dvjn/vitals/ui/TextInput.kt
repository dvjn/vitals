package dev.dvjn.vitals.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.unit.dp
import dev.dvjn.vitals.ui.theme.Body
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.ControlShape
import dev.dvjn.vitals.ui.theme.LabelText
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.Vitals

/** A labelled text field; its edge darkens while focused, and its error shows under it. */
@Composable
fun TextInput(
    label: String,
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String = "",
    error: String? = null,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    onGo: () -> Unit = {},
) {
    val c = Vitals.colors
    var focused by remember { mutableStateOf(false) }
    Column {
        LabelText(label, Modifier.padding(bottom = 6.dp))
        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            singleLine = true,
            textStyle = Body.copy(color = c.fg),
            cursorBrush = SolidColor(c.fg),
            keyboardOptions = keyboardOptions,
            keyboardActions = KeyboardActions(onGo = { onGo() }),
            modifier = Modifier
                .fillMaxWidth()
                .onFocusChanged { focused = it.isFocused },
            decorationBox = { inner ->
                Box(
                    Modifier
                        .fillMaxWidth()
                        .heightIn(min = 52.dp)
                        .background(c.card, ControlShape)
                        .border(if (focused) 2.dp else 1.dp, if (focused) c.fg else if (error != null) c.danger else c.line, ControlShape)
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                    contentAlignment = Alignment.CenterStart,
                ) {
                    if (value.isEmpty()) BodyText(placeholder, color = c.mute)
                    inner()
                }
            },
        )
        if (error != null) BodyText(error, Modifier.padding(top = 6.dp), color = c.danger, style = Meta)
    }
}
