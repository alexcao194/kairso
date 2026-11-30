package com.kairso.app.ui.components

import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.platform.LocalResources
import com.kairso.app.AppContainer
import com.kairso.app.R
import com.kairso.app.data.api.ApiException
import com.kairso.app.data.api.generated.UserResponse
import com.kairso.app.data.api.generated.WorkspaceResponse
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch

val LocalApp = staticCompositionLocalOf<AppContainer> { error("AppContainer not provided") }
val LocalSnackbar = staticCompositionLocalOf { SnackbarHostState() }

/** The workspace the user is working in, with who they are and what they may do there. */
data class WorkspaceCtx(
    val id: String,
    val workspace: WorkspaceResponse? = null,
    val me: UserResponse? = null,
    val role: String? = null,
    val permissions: Set<String> = emptySet(),
) {
    val isAdmin get() = role == "holder" || role == "admin"
    val isHolder get() = role == "holder"
    fun can(permission: String) = role == "holder" || permission in permissions
}

val LocalWorkspace = staticCompositionLocalOf { WorkspaceCtx("") }

/** Result of a fetch that refetches when its keys change or a realtime topic it depends on fires. */
@Stable
class QueryState<T> {
    var data by mutableStateOf<T?>(null)
        internal set
    var error by mutableStateOf<Throwable?>(null)
        internal set
    var loading by mutableStateOf(true)
        internal set
    internal var version by mutableIntStateOf(0)

    fun refresh() { version++ }
    /** Replace the cached value after a local change (optimistic update). */
    fun set(value: T) { data = value }
}

@Composable
fun <T> rememberQuery(vararg keys: Any?, topics: Set<String> = emptySet(), fetch: suspend () -> T): QueryState<T> {
    val app = LocalApp.current
    val state = remember(*keys) { QueryState<T>() }
    val latestFetch by rememberUpdatedState(fetch)
    LaunchedEffect(state, state.version) {
        state.loading = true
        try {
            state.data = latestFetch()
            state.error = null
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (e: Throwable) {
            state.error = e
        }
        state.loading = false
    }
    if (topics.isNotEmpty()) {
        LaunchedEffect(state) {
            app.realtime.invalidations.collect { hit -> if (hit.any { it in topics }) state.refresh() }
        }
    }
    return state
}

/** A list fetched page by page (`page`/`limit`/`hasMore` envelopes). */
@Stable
class PagedState<T> {
    val items = mutableStateListOf<T>()
    var loading by mutableStateOf(true)
        internal set
    var error by mutableStateOf<Throwable?>(null)
        internal set
    var hasMore by mutableStateOf(false)
        internal set
    internal var page = 1
    internal var version by mutableIntStateOf(0)
    internal var wantMore by mutableIntStateOf(0)

    fun refresh() { version++ }
    fun loadMore() { if (hasMore && !loading) wantMore++ }
}

data class Page<T>(val items: List<T>, val hasMore: Boolean)

@Composable
fun <T> rememberPaged(vararg keys: Any?, topics: Set<String> = emptySet(), fetch: suspend (page: Int) -> Page<T>): PagedState<T> {
    val app = LocalApp.current
    val state = remember(*keys) { PagedState<T>() }
    val latestFetch by rememberUpdatedState(fetch)
    LaunchedEffect(state, state.version) {
        state.loading = true
        try {
            val p = latestFetch(1)
            state.items.clear(); state.items.addAll(p.items)
            state.hasMore = p.hasMore; state.page = 1; state.error = null
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (e: Throwable) {
            state.error = e
        }
        state.loading = false
    }
    LaunchedEffect(state, state.wantMore) {
        if (state.wantMore == 0) return@LaunchedEffect
        state.loading = true
        try {
            val p = latestFetch(state.page + 1)
            state.items.addAll(p.items); state.hasMore = p.hasMore; state.page++
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (e: Throwable) {
            state.error = e
        }
        state.loading = false
    }
    if (topics.isNotEmpty()) {
        LaunchedEffect(state) {
            app.realtime.invalidations.collect { hit -> if (hit.any { it in topics }) state.refresh() }
        }
    }
    return state
}

/** Runs mutations: shows a snackbar on failure and tracks whether one is in flight. */
@Stable
class Actions(private val scope: CoroutineScope, private val snackbar: SnackbarHostState, private val describe: (Throwable) -> String) {
    var busy by mutableStateOf(false)
        private set

    fun run(successMessage: String? = null, onError: ((Throwable) -> Unit)? = null, block: suspend () -> Unit) {
        scope.launch {
            busy = true
            try {
                block()
                successMessage?.let { snackbar.showSnackbar(it) }
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Throwable) {
                onError?.invoke(e)
                snackbar.showSnackbar(describe(e))
            } finally {
                busy = false
            }
        }
    }
}

@Composable
fun rememberActions(): Actions {
    val scope = rememberCoroutineScope()
    val snackbar = LocalSnackbar.current
    val res = LocalResources.current
    return remember(scope, snackbar, res) {
        Actions(scope, snackbar) { e ->
            when {
                e is ApiException && e.status == 403 -> res.getString(R.string.common_permission_denied)
                e is java.io.IOException -> res.getString(R.string.common_offline)
                else -> e.message ?: res.getString(R.string.common_error)
            }
        }
    }
}
