package com.kairso.app.data.session

import android.content.Context
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import com.kairso.app.BuildConfig
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking

private val Context.dataStore by preferencesDataStore(name = "kairso_session")

/** What the app remembers between launches. */
data class Session(
    val serverUrl: String = BuildConfig.DEFAULT_SERVER_URL,
    val accessToken: String? = null,
    val refreshToken: String? = null,
    /** A personal API key (`ksk_…`) used instead of Firebase sign-in. */
    val apiKey: String? = null,
    val workspaceId: String? = null,
    val themeMode: String = "system",
) {
    val isSignedIn get() = accessToken != null || apiKey != null
}

/**
 * Session state backed by DataStore. Reads are synchronous from an in-memory
 * copy ([current]) so the HTTP layer never waits on disk.
 */
class SessionStore(private val context: Context) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val _state = MutableStateFlow(Session())
    val state: StateFlow<Session> = _state
    val current: Session get() = _state.value

    private val _expired = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    /** Emits when the refresh token no longer works and the user must sign in again. */
    val expired: SharedFlow<Unit> = _expired

    private object Keys {
        val server = stringPreferencesKey("server_url")
        val access = stringPreferencesKey("access_token")
        val refresh = stringPreferencesKey("refresh_token")
        val apiKey = stringPreferencesKey("api_key")
        val workspace = stringPreferencesKey("workspace_id")
        val theme = stringPreferencesKey("theme_mode")
    }

    init {
        runBlocking {
            val p = context.dataStore.data.first()
            _state.value = Session(
                serverUrl = p[Keys.server] ?: BuildConfig.DEFAULT_SERVER_URL,
                accessToken = p[Keys.access],
                refreshToken = p[Keys.refresh],
                apiKey = p[Keys.apiKey],
                workspaceId = p[Keys.workspace],
                themeMode = p[Keys.theme] ?: "system",
            )
        }
    }

    private fun update(transform: (Session) -> Session) {
        val next = transform(_state.value)
        _state.value = next
        scope.launch {
            context.dataStore.edit { p ->
                fun put(key: androidx.datastore.preferences.core.Preferences.Key<String>, v: String?) {
                    if (v == null) p.remove(key) else p[key] = v
                }
                put(Keys.server, next.serverUrl)
                put(Keys.access, next.accessToken)
                put(Keys.refresh, next.refreshToken)
                put(Keys.apiKey, next.apiKey)
                put(Keys.workspace, next.workspaceId)
                put(Keys.theme, next.themeMode)
            }
        }
    }

    fun setServerUrl(url: String) = update { it.copy(serverUrl = url.trim().trimEnd('/').ifBlank { BuildConfig.DEFAULT_SERVER_URL }) }
    fun setTokens(access: String, refresh: String?) = update { it.copy(accessToken = access, refreshToken = refresh ?: it.refreshToken, apiKey = null) }
    fun setApiKey(key: String) = update { it.copy(apiKey = key.trim(), accessToken = null, refreshToken = null) }
    fun setWorkspace(id: String?) = update { it.copy(workspaceId = id) }
    fun setThemeMode(mode: String) = update { it.copy(themeMode = mode) }
    fun signOut() = update { Session(serverUrl = it.serverUrl, themeMode = it.themeMode) }

    fun signalExpired() {
        if (current.isSignedIn) {
            signOut()
            _expired.tryEmit(Unit)
        }
    }
}
