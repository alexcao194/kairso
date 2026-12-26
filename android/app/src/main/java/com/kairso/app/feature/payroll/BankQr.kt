package com.kairso.app.feature.payroll

import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import com.kairso.app.R
import com.kairso.app.data.api.generated.BankAccountResponse
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.rememberActions
import com.kairso.app.ui.components.shareBytes
import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.theme.K

/** What saving an account does to its QR picture. */
sealed interface QrChoice {
    data object Keep : QrChoice
    data object Remove : QrChoice
    data class New(val uri: Uri) : QrChoice
}

/** The QR picture in the account form. A new one is uploaded when the form is saved. */
@Composable
fun BankQrField(saved: String?, choice: QrChoice, onChange: (QrChoice) -> Unit) {
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri -> if (uri != null) onChange(QrChoice.New(uri)) }
    val picture: Any? = when (choice) {
        QrChoice.Keep -> saved?.ifBlank { null }
        QrChoice.Remove -> null
        is QrChoice.New -> choice.uri
    }
    Column {
        Text(stringResource(R.string.bank_qr), style = MaterialTheme.typography.titleSmall)
        Text(stringResource(R.string.bank_qr_hint), style = MaterialTheme.typography.bodySmall, color = K.colors.inkFaint)
        if (picture != null) QrPicture(picture, 160.dp)
        Row {
            TextButton(onClick = { picker.launch("image/*") }) { Text(stringResource(if (picture == null) R.string.bank_qr_add else R.string.bank_qr_change)) }
            if (picture != null) TextButton(onClick = { onChange(QrChoice.Remove) }) { Text(stringResource(R.string.bank_qr_remove)) }
        }
    }
}

/** On white, so that dark mode doesn't stop a camera from reading it. */
@Composable
private fun QrPicture(model: Any, maxHeight: Dp) = AsyncImage(
    model = model, contentDescription = stringResource(R.string.bank_qr), contentScale = ContentScale.Fit,
    modifier = Modifier.fillMaxWidth().heightIn(min = 120.dp, max = maxHeight).clip(RoundedCornerShape(12.dp)).background(Color.White),
)

/** Opens the account's QR picture; nothing when it has none. */
@Composable
fun BankQrButton(a: BankAccountResponse) {
    val url = a.qrUrl?.ifBlank { null } ?: return
    var open by remember { mutableStateOf(false) }
    IconButton(onClick = { open = true }) { Icon(Solar.QrCode, stringResource(R.string.bank_qr), tint = K.colors.accentInk) }
    if (open) QrDialog(a, url) { open = false }
}

/** Saved or shared from here: a banking app on this same phone can only read it from the photos. */
@Composable
private fun QrDialog(a: BankAccountResponse, url: String, onDismiss: () -> Unit) {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val actions = rememberActions()
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("${a.bankName.orEmpty()} ${a.accountNumber.orEmpty()}") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                QrPicture(url, 420.dp)
                Text(a.accountHolder.orEmpty(), color = K.colors.inkMuted)
            }
        },
        confirmButton = {
            TextButton(onClick = {
                actions.run {
                    val ext = url.substringAfterLast('.', "jpg").lowercase()
                    shareBytes(ctx, app.client.download(url), "QR_${a.accountNumber.orEmpty()}.$ext", "image/" + if (ext == "jpg") "jpeg" else ext)
                }
            }) { Text(stringResource(R.string.bank_qr_share)) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.common_close)) } },
    )
}
