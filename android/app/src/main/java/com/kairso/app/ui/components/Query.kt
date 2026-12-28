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
    /** Optional features, off by default. Payroll is computed from KPI, so it is never on alone. */
    val kpiOn get() = workspace?.kpiEnabled == true
    val payrollOn get() = workspace?.payrollEnabled == true

    /** False for a permission that belongs to a feature the workspace has not turned on. */
    fun permInUse(permission: String) = when (permission) {
        "kpi.settings" -> kpiOn
        "payroll.manage" -> payrollOn
        else -> true
    }
    fun can(permission: String) = permInUse(permission) && (role == "holder" || permission in permissions)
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

/**
 * Runs mutations and tracks whether one is in flight. Failures show as a toast: the shell's snackbar sits
 * under bottom sheets and dialogs, where most mutations start, so an error there would go unseen.
 * The snackbar for [successMessage] is launched separately so `busy` never waits on it.
 */
@Stable
class Actions(
    private val scope: CoroutineScope,
    private val snackbar: SnackbarHostState,
    private val showError: (String) -> Unit,
    private val describe: (Throwable) -> String,
) {
    var busy by mutableStateOf(false)
        private set

    /** [errorMessage] may replace the default text for an error (null keeps it). */
    fun run(successMessage: String? = null, onError: ((Throwable) -> Unit)? = null, errorMessage: ((Throwable) -> String?)? = null, block: suspend () -> Unit) {
        if (busy) return
        scope.launch {
            busy = true
            try {
                block()
                busy = false
                successMessage?.let { scope.launch { snackbar.showSnackbar(it) } }
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Throwable) {
                busy = false
                onError?.invoke(e)
                showError(errorMessage?.invoke(e) ?: describe(e))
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
    val context = androidx.compose.ui.platform.LocalContext.current
    return remember(scope, snackbar, res, context) {
        Actions(scope, snackbar, { msg -> android.widget.Toast.makeText(context, msg, android.widget.Toast.LENGTH_LONG).show() }) { e ->
            when {
                e is ApiException && e.status == 403 -> res.getString(R.string.common_permission_denied)
                e is java.io.IOException -> res.getString(R.string.common_offline)
                else -> e.message ?: res.getString(R.string.common_error)
            }
        }
    }
}
