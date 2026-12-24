package com.kairso.app.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.data.update.UpdateState
import com.kairso.app.domain.formatBytes
import com.kairso.app.ui.icons.Solar
import com.kairso.app.ui.theme.K

/** Yellow dot shown while a newer version is available. */
@Composable
fun UpdateDot(version: String, modifier: Modifier = Modifier) {
    val label = stringResource(R.string.update_available, version)
    Box(
        modifier.size(12.dp).background(Color(0xFFFFC107), CircleShape).border(2.dp, K.colors.bg, CircleShape)
            .semantics { contentDescription = label },
    )
}

/** "New version" row: a tap downloads the APK and opens the installer. Nothing when up to date. */
@Composable
fun UpdateRow() {
    val updater = LocalApp.current.updater
    val update by updater.available.collectAsState()
    val state by updater.state.collectAsState()
    val u = update ?: return
    ListRow(
        stringResource(R.string.update_available, u.versionName),
        subtitle = when (val s = state) {
            UpdateState.Idle -> stringResource(R.string.update_tap_install, formatBytes(u.size))
            is UpdateState.Downloading -> stringResource(R.string.update_downloading, s.percent)
            UpdateState.Ready -> stringResource(R.string.update_ready)
            UpdateState.Failed -> stringResource(R.string.update_failed)
        },
        leading = { IconTile(Solar.Download, K.colors.amber, 30.dp) },
        trailing = {
            val s = state
            if (s is UpdateState.Downloading) CircularProgressIndicator(progress = { s.percent / 100f }, modifier = Modifier.size(22.dp), strokeWidth = 2.5.dp)
            else UpdateDot(u.versionName)
        },
        onClick = { updater.update() },
    )
}
