package com.kairso.app

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kairso.app.feature.auth.LoginScreen
import com.kairso.app.feature.workspace.WorkspacePickerScreen
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalSnackbar
import com.kairso.app.ui.shell.MainShell
import com.kairso.app.ui.theme.KairsoTheme

class MainActivity : ComponentActivity() {
    /** Data of the push notification the app was opened from, consumed by the shell. */
    private var pushData by mutableStateOf<Map<String, String>?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        pushData = intent.pushData()
        val app = container
        setContent {
            val session by app.session.state.collectAsStateWithLifecycle()
            val snackbar = remember { SnackbarHostState() }
            val expiredText = getString(R.string.session_expired)
            LaunchedEffect(Unit) { app.session.expired.collect { snackbar.showSnackbar(expiredText) } }
            KairsoTheme(session.themeMode) {
                CompositionLocalProvider(LocalApp provides app, LocalSnackbar provides snackbar) {
                    when {
                        !session.isSignedIn -> LoginScreen()
                        session.workspaceId == null -> WorkspacePickerScreen()
                        else -> MainShell(
                            workspaceId = session.workspaceId!!,
                            pushData = pushData,
                            onPushHandled = { pushData = null },
                        )
                    }
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        intent.pushData()?.let { pushData = it }
    }

    private fun Intent.pushData(): Map<String, String>? {
        val keys = extras?.keySet()?.filter { it.startsWith("push_") } ?: return null
        if (keys.isEmpty()) return null
        return keys.associate { it.removePrefix("push_") to (extras?.getString(it) ?: "") }
    }
}
