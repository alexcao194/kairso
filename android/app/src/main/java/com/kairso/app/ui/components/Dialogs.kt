package com.kairso.app.ui.components

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TimePicker
import androidx.compose.material3.rememberDatePickerState
import androidx.compose.material3.SheetValue
import androidx.compose.material3.rememberBottomSheetState
import androidx.compose.material3.rememberTimePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.realtime.Topic
import com.kairso.app.domain.fmtDate
import com.kairso.app.ui.theme.K
import java.time.Instant
import java.time.LocalDate
import java.time.LocalTime
import java.time.ZoneOffset

@Composable
fun ConfirmDialog(
    text: String,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
    title: String? = null,
    confirmLabel: String = stringResource(R.string.common_delete),
    danger: Boolean = true,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = title?.let { { Text(it) } },
        text = { Text(text) },
        confirmButton = {
            TextButton(onClick = { onConfirm(); onDismiss() }) {
                Text(confirmLabel, color = if (danger) K.colors.danger else K.colors.accent)
            }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.common_cancel)) } },
    )
}

/** One field in a [FormDialog]. */
data class FormField(
    val key: String,
    val label: String,
    val initial: String = "",
    val multiline: Boolean = false,
    val keyboard: KeyboardType = KeyboardType.Text,
    val required: Boolean = false,
    val hint: String? = null,
)

/** A dialog with one or more text fields; returns the values by key. */
@Composable
fun FormDialog(
    title: String,
    fields: List<FormField>,
    onDismiss: () -> Unit,
    confirmLabel: String = stringResource(R.string.common_save),
    extra: (@Composable () -> Unit)? = null,
    canConfirm: Boolean = true,
    onConfirm: (Map<String, String>) -> Unit,
) {
    val values = remember { fields.associate { it.key to mutableStateOf(it.initial) } }
    val valid = canConfirm && fields.all { !it.required || values.getValue(it.key).value.isNotBlank() }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                fields.forEach { f ->
                    var v by values.getValue(f.key)
                    OutlinedTextField(
                        value = v,
                        onValueChange = { v = it },
                        label = { Text(if (f.required) "${f.label} *" else f.label) },
                        supportingText = f.hint?.let { { Text(it) } },
                        singleLine = !f.multiline,
                        minLines = if (f.multiline) 3 else 1,
                        keyboardOptions = KeyboardOptions(keyboardType = f.keyboard),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                extra?.invoke()
            }
        },
        confirmButton = {
            TextButton(enabled = valid, onClick = { onConfirm(values.mapValues { it.value.value.trim() }); onDismiss() }) { Text(confirmLabel) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.common_cancel)) } },
    )
}

@Composable
fun TextFieldDialog(
    title: String,
    label: String,
    initial: String = "",
    multiline: Boolean = false,
    keyboard: KeyboardType = KeyboardType.Text,
    onDismiss: () -> Unit,
    onConfirm: (String) -> Unit,
) = FormDialog(title, listOf(FormField("v", label, initial, multiline, keyboard, required = !multiline)), onDismiss) { onConfirm(it.getValue("v")) }

data class SheetOption<T>(val value: T, val label: String, val leading: (@Composable () -> Unit)? = null, val subtitle: String? = null)

/** Bottom sheet that picks one value. */
@Composable
fun <T> OptionsSheet(
    title: String,
    options: List<SheetOption<T>>,
    selected: T? = null,
    onDismiss: () -> Unit,
    onSelect: (T) -> Unit,
) {
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = rememberBottomSheetState(SheetValue.Hidden, if (options.size > 6) setOf(SheetValue.Hidden, SheetValue.Expanded) else setOf(SheetValue.Hidden, SheetValue.PartiallyExpanded, SheetValue.Expanded))) {
        Text(title, style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
        LazyColumn(Modifier.navigationBarsPadding()) {
            items(options) { o ->
                ListRow(
                    o.label,
                    subtitle = o.subtitle,
                    leading = o.leading,
                    trailing = if (o.value == selected) ({ Icon(Icons.Default.Check, null, tint = K.colors.accent) }) else null,
                    onClick = { onSelect(o.value); onDismiss() },
                )
            }
        }
    }
}

/** Bottom sheet that toggles several values and confirms with Done. */
@Composable
fun <T> MultiSelectSheet(
    title: String,
    options: List<SheetOption<T>>,
    initial: Set<T>,
    onDismiss: () -> Unit,
    onDone: (Set<T>) -> Unit,
) {
    val chosen = remember { mutableStateListOf<T>().apply { addAll(initial) } }
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(title, style = MaterialTheme.typography.titleMedium, modifier = Modifier.weight(1f))
            TextButton(onClick = { onDone(chosen.toSet()); onDismiss() }) { Text(stringResource(R.string.common_done)) }
        }
        LazyColumn(Modifier.navigationBarsPadding()) {
            items(options) { o ->
                val on = o.value in chosen
                ListRow(
                    o.label, subtitle = o.subtitle, leading = o.leading,
                    trailing = { if (on) Icon(Icons.Default.Check, null, tint = K.colors.accent) },
                    onClick = { if (on) chosen.remove(o.value) else chosen.add(o.value) },
                )
            }
        }
    }
}

@Composable
fun DatePickDialog(initial: LocalDate?, onDismiss: () -> Unit, onClear: (() -> Unit)? = null, onPick: (LocalDate) -> Unit) {
    val state = rememberDatePickerState(initialSelectedDateMillis = (initial ?: LocalDate.now()).atStartOfDay().toInstant(ZoneOffset.UTC).toEpochMilli())
    DatePickerDialog(
        onDismissRequest = onDismiss,
        confirmButton = {
            TextButton(onClick = {
                state.selectedDateMillis?.let { onPick(Instant.ofEpochMilli(it).atZone(ZoneOffset.UTC).toLocalDate()) }
                onDismiss()
            }) { Text(stringResource(R.string.common_select)) }
        },
        dismissButton = {
            Row {
                if (onClear != null) TextButton(onClick = { onClear(); onDismiss() }) { Text(stringResource(R.string.common_clear)) }
                TextButton(onClick = onDismiss) { Text(stringResource(R.string.common_cancel)) }
            }
        },
    ) { DatePicker(state) }
}

@Composable
fun TimePickDialog(initial: LocalTime?, onDismiss: () -> Unit, onPick: (LocalTime) -> Unit) {
    val t = initial ?: LocalTime.of(8, 0)
    val state = rememberTimePickerState(t.hour, t.minute, is24Hour = true)
    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = { TextButton(onClick = { onPick(LocalTime.of(state.hour, state.minute)); onDismiss() }) { Text(stringResource(R.string.common_select)) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.common_cancel)) } },
        text = { TimePicker(state) },
    )
}

/** A read-only field that opens a date picker. */
@Composable
fun DateField(label: String, value: LocalDate?, onChange: (LocalDate?) -> Unit, modifier: Modifier = Modifier, clearable: Boolean = true) {
    var open by remember { mutableStateOf(false) }
    PropertyRow(label, modifier, onClick = { open = true }) {
        Mono(if (value == null) "dd/mm/yyyy" else fmtDate(value), color = if (value == null) K.colors.inkFaint else K.colors.ink, size = 14)
    }
    if (open) DatePickDialog(value, onDismiss = { open = false }, onClear = if (clearable) ({ onChange(null) }) else null) { onChange(it) }
}

@Composable
fun SwitchRow(label: String, checked: Boolean, onChange: (Boolean) -> Unit, subtitle: String? = null) {
    ListRow(label, subtitle = subtitle, trailing = { Switch(checked, onChange) }, onClick = { onChange(!checked) })
}

/** Workspace members, for assigning people. */
@Composable
fun MemberPickerSheet(
    title: String,
    excludeIds: Set<String> = emptySet(),
    onDismiss: () -> Unit,
    onPick: (userId: String, name: String) -> Unit,
) {
    val app = LocalApp.current
    val ws = LocalWorkspace.current
    val members = rememberQuery(ws.id, topics = setOf(Topic.MEMBERS)) {
        app.api.listWorkspaceMembers(ws.id, limit = 200).items.orEmpty().filter { it.status?.value != "pending" }
    }
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Text(title, style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
        QueryContent(members) { list ->
            LazyColumn(Modifier.navigationBarsPadding().heightIn(max = 520.dp)) {
                items(list.filter { it.userId !in excludeIds }) { m ->
                    ListRow(
                        m.userName ?: m.userAlias.orEmpty(),
                        subtitle = m.userAlias?.let { "@$it" },
                        leading = { Avatar(m.userName, url = m.userAvatar, size = 32.dp) },
                        onClick = { onPick(m.userId.orEmpty(), m.userName.orEmpty()); onDismiss() },
                    )
                }
            }
        }
        Spacer(Modifier.size(16.dp))
    }
}

@Composable
fun Clickable(onClick: () -> Unit, content: @Composable () -> Unit) {
    Column(Modifier.clickable(onClick = onClick)) { content() }
}
