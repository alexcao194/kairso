package com.kairso.app.ui.shell

import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.compose.ui.Alignment
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.Box
import com.kairso.app.ui.icons.Solar
import android.Manifest
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Inbox
import androidx.compose.material.icons.filled.Lightbulb
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.Badge
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.material3.adaptive.navigationsuite.NavigationSuiteType
import androidx.compose.material3.adaptive.navigationsuite.NavigationSuiteScaffoldDefaults
import androidx.compose.material3.adaptive.navigationsuite.NavigationSuiteScaffold
import androidx.compose.material3.adaptive.navigationsuite.NavigationSuiteDefaults
import androidx.compose.material3.adaptive.currentWindowAdaptiveInfoV2
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import com.kairso.app.ui.theme.KairsoTheme
import com.kairso.app.ui.theme.DEFAULT_BRAND
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.navigation.NavHostController
import androidx.navigation.NavType
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import androidx.navigation.navArgument
import com.kairso.app.R
import com.kairso.app.data.realtime.Topic
import com.kairso.app.feature.analytics.AnalyticsScreen
import com.kairso.app.feature.analytics.KpiSheetScreen
import com.kairso.app.feature.analytics.MemberBreakdownScreen
import com.kairso.app.feature.calendar.CalendarScreen
import com.kairso.app.feature.files.FilesScreen
import com.kairso.app.feature.home.HomeScreen
import com.kairso.app.feature.inbox.InboxScreen
import com.kairso.app.feature.meetings.MeetingDetailScreen
import com.kairso.app.feature.meetings.MeetingsScreen
import com.kairso.app.feature.org.OrgScreen
import com.kairso.app.feature.performance.PerformanceScreen
import com.kairso.app.feature.projects.ProjectScreen
import com.kairso.app.feature.projects.ProjectsScreen
import com.kairso.app.feature.profile.ProfileScreen
import com.kairso.app.feature.quotes.CustomersScreen
import com.kairso.app.feature.quotes.QuoteDetailScreen
import com.kairso.app.feature.quotes.QuotesScreen
import com.kairso.app.feature.settings.SettingsScreen
import com.kairso.app.feature.settings.SettingsSectionScreen
import com.kairso.app.feature.settings.WhatsNewScreen
import com.kairso.app.feature.tasks.MyTasksScreen
import com.kairso.app.feature.tasks.TaskDetailScreen
import com.kairso.app.feature.threads.ThreadsScreen
import com.kairso.app.feature.workspace.WorkspacePickerScreen
import com.kairso.app.ui.components.Avatar
import com.kairso.app.ui.components.ConfirmDialog
import com.kairso.app.ui.components.IconTile
import com.kairso.app.ui.components.KDivider
import com.kairso.app.ui.components.ListRow
import com.kairso.app.ui.components.LoadingBox
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalSnackbar
import com.kairso.app.ui.components.LocalWorkspace
import com.kairso.app.ui.components.UpdateDot
import com.kairso.app.ui.components.UpdateRow
import com.kairso.app.ui.components.WorkspaceCtx
import com.kairso.app.ui.components.rememberQuery
import com.kairso.app.ui.theme.Hue
import com.kairso.app.ui.theme.K
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import androidx.compose.runtime.rememberCoroutineScope

/** Navigation entry points shared by every screen (only ids travel through routes). */
class Nav(private val controller: NavHostController, val openMenu: () -> Unit) {
    /**
     * Opens [route]. A tab's own screen (e.g. "calendar?tab=late" from Home) switches to that tab
     * instead of being stacked on the current one: stacked on Home it was later restored when Home
     * was tapped, so "Tổng quan" showed the calendar.
     */
    fun go(route: String) {
        if (route.substringBefore("?") in TAB_ROUTES) tab(route, fresh = true)
        else controller.navigate(route) { launchSingleTop = true }
    }
    fun back() { controller.popBackStack() }
    fun task(id: String) = go("task/$id")
    fun project(id: String, tab: String = "tasks") = go("project/$id?tab=$tab")
    fun quote(id: String) = go("quote/$id")
    fun meeting(id: String) = go("meeting/$id")
    fun member(id: String) = go("member/$id")
    /** Someone's profile; null is the user's own. */
    fun profile(id: String? = null) = go(if (id == null) "profile" else "profile/$id")
    fun settings(section: String) = go("settings/$section")

    /**
     * Jump to a top-level tab, keeping one copy of it on the stack. Home is the start destination,
     * so it is reached by popping back to it. [fresh] opens the tab with the route's arguments
     * instead of restoring where the user left it.
     */
    fun tab(route: String, fresh: Boolean = false) {
        val start = controller.graph.startDestinationId
        if (route == "home") {
            controller.popBackStack(start, inclusive = false, saveState = true)
            return
        }
        controller.navigate(route) {
            popUpTo(start) { saveState = true }
            launchSingleTop = true
            restoreState = !fresh
        }
    }
}

val LocalNav = staticCompositionLocalOf<Nav> { error("Nav not provided") }

/** Where a notification (in-app or push) should take the user; mirrors web/lib/domain/notification.ts. */
fun notificationRoute(d: Map<String, String>): String? {
    val projectId = d["projectId"].orEmpty()
    val target = d["targetID"] ?: d["targetId"] ?: d["taskId"] ?: ""
    return when (d["type"]) {
        "task_assigned", "task_unassigned", "task_status_updated", "task_fault_holder_assigned",
        "task_fault_holder_unassigned", "task_deadline_reminder", "task_comment_added", "task_mentioned", "task_updated" ->
            when {
                target.isNotEmpty() -> "task/$target"
                projectId.isNotEmpty() -> "project/$projectId?tab=tasks"
                else -> null
            }
        "project_member_added", "project_member_role_updated", "project_transferred" -> if (target.isNotEmpty()) "project/$target?tab=tasks" else "projects"
        "workspace_member_role_updated" -> "settings/members"
        "workspace_invitation" -> "workspaces"
        "initiative_created" -> "performance?tab=initiatives"
        "customer_feedback_created" -> "performance?tab=feedbacks"
        "project_feedback_created" -> if (projectId.isNotEmpty()) "project/$projectId?tab=feedback" else null
        "kpi_sheet_to_sign", "kpi_sheet_completed", "kpi_sheet_returned" -> if (target.isNotEmpty()) "kpi-sheet/$target?month=${d["period"].orEmpty()}" else "analytics?tab=sheets"
        "late_log_created" -> "calendar?tab=late"
        "work_schedule_registration" -> "calendar?tab=team"
        "attendance_correction_request_submitted", "attendance_correction_request_approved", "attendance_correction_request_rejected" -> "calendar?tab=requests"
        "attendance_check_in_reminder", "attendance_check_out_reminder", "work_schedule_approved", "work_schedule_rejected" -> "calendar?tab=month"
        "daily_report_reminder" -> "calendar?tab=reports"
        else -> null
    }
}

private data class TabItem(val route: String, val label: Int, val icon: ImageVector, val selectedIcon: ImageVector)

private val TAB_ROUTES = setOf("home", "inbox", "my-tasks", "threads", "calendar")

private val TABS = listOf(
    TabItem("home", R.string.nav_home, Solar.Home, Solar.Bold.Home),
    TabItem("inbox", R.string.nav_inbox, Solar.Inbox, Solar.Bold.Inbox),
    TabItem("my-tasks", R.string.nav_my_tasks, Solar.CheckSquare, Solar.Bold.CheckSquare),
    TabItem("threads", R.string.nav_threads, Solar.Chat, Solar.Bold.Chat),
    TabItem("calendar", R.string.nav_calendar, Solar.Calendar, Solar.Bold.Calendar),
)

@Composable
fun MainShell(workspaceId: String, pushData: Map<String, String>?, onPushHandled: () -> Unit) {
    val app = LocalApp.current
    val controller = rememberNavController()
    var menuOpen by rememberSaveable { mutableStateOf(false) }
    val nav = remember(controller) { Nav(controller) { menuOpen = true } }

    val ctx = rememberQuery(workspaceId, topics = setOf(Topic.ME, Topic.WORKSPACES, Topic.MEMBERS)) {
        coroutineScope {
            val me = async { app.api.getCurrentUser() }
            val perms = async { runCatching { app.api.getPermissions(workspaceId) }.getOrNull() }
            val list = async { app.api.listWorkspaces(limit = 100).items.orEmpty() }
            val ws = list.await().firstOrNull { it.id == workspaceId }
            if (ws == null && list.await().isNotEmpty()) app.session.setWorkspace(null)
            WorkspaceCtx(
                id = workspaceId, workspace = ws, me = me.await(),
                role = perms.await()?.role, permissions = perms.await()?.mine.orEmpty().toSet(),
            )
        }
    }
    val unread = rememberQuery(workspaceId, topics = setOf(Topic.NOTIFICATIONS)) {
        app.api.getUnreadNotificationCount(workspaceId).unreadCount ?: 0
    }
    val myCount = rememberQuery(workspaceId, topics = setOf(Topic.TASKS)) { app.api.countMyActiveTasks(workspaceId).count ?: 0 }
    val threadCount = rememberQuery(workspaceId, topics = setOf(Topic.COMMENTS)) { app.api.countThreads(workspaceId).count ?: 0 }

    DisposableEffect(Unit) {
        app.realtime.start()
        onDispose { app.realtime.stop() }
    }
    val notifPermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { app.push.register() }
    LaunchedEffect(Unit) {
        if (Build.VERSION.SDK_INT >= 33) notifPermission.launch(Manifest.permission.POST_NOTIFICATIONS) else app.push.register()
    }
    LifecycleResumeEffect(Unit) {
        app.updater.check()
        onPauseOrDispose { }
    }
    LaunchedEffect(pushData) {
        val d = pushData ?: return@LaunchedEffect
        d["workspaceId"]?.takeIf { it.isNotBlank() && it != workspaceId }?.let { app.session.setWorkspace(it) }
        notificationRoute(d)?.let { nav.go(it) }
        onPushHandled()
    }

    val wctx = ctx.data
    if (wctx == null) {
        LoadingBox()
        return
    }
    val backStack by controller.currentBackStackEntryAsState()
    val currentRoute = backStack?.destination?.route
    val showTabs = TABS.any { currentRoute?.substringBefore("?") == it.route }

    val session by app.session.state.collectAsState()
    // Inside a workspace the accent is its brand color (as on the web).
    KairsoTheme(session.themeMode, wctx.workspace?.brandColor ?: DEFAULT_BRAND) {
    CompositionLocalProvider(LocalWorkspace provides wctx, LocalNav provides nav) {
        // Material 3 adaptive navigation: a bottom bar on phones, a rail on tablets and unfolded foldables.
        val suiteType = if (showTabs) NavigationSuiteScaffoldDefaults.navigationSuiteType(currentWindowAdaptiveInfoV2()) else NavigationSuiteType.None
        NavigationSuiteScaffold(
            layoutType = suiteType,
            containerColor = MaterialTheme.colorScheme.background,
            navigationSuiteColors = NavigationSuiteDefaults.colors(
                shortNavigationBarContainerColor = MaterialTheme.colorScheme.surfaceContainerLowest,
                navigationBarContainerColor = MaterialTheme.colorScheme.surfaceContainerLowest,
            ),
            navigationSuiteItems = {
                TABS.forEach { t ->
                    val badge = when (t.route) {
                        "inbox" -> unread.data ?: 0
                        "my-tasks" -> myCount.data ?: 0
                        "threads" -> threadCount.data ?: 0
                        else -> 0
                    }
                    val selected = currentRoute?.substringBefore("?") == t.route
                    item(
                        selected = selected,
                        onClick = { nav.tab(t.route) },
                        icon = { Icon(if (selected) t.selectedIcon else t.icon, null) },
                        label = { Text(stringResource(t.label), maxLines = 1) },
                        badge = if (badge > 0) ({
                            if (t.route == "inbox") Badge { Text(if (badge > 99) "99+" else "$badge") }
                            else Badge(containerColor = MaterialTheme.colorScheme.secondaryContainer) { Text(if (badge > 99) "99+" else "$badge") }
                        }) else null,
                    )
                }
            },
        ) {
        Scaffold(snackbarHost = { SnackbarHost(LocalSnackbar.current) }, contentWindowInsets = WindowInsets(0)        ) { pad ->
            NavHost(controller, startDestination = "home", modifier = Modifier.padding(pad)) {
                composable("home") { HomeScreen() }
                composable("inbox") { InboxScreen() }
                composable("my-tasks") { MyTasksScreen() }
                composable("threads") { ThreadsScreen() }
                composable("calendar?tab={tab}", arguments = listOf(navArgument("tab") { type = NavType.StringType; defaultValue = "month" })) {
                    CalendarScreen(initialTab = it.arguments?.getString("tab") ?: "month")
                }
                composable("projects") { ProjectsScreen() }
                composable(
                    "project/{projectId}?tab={tab}",
                    arguments = listOf(navArgument("projectId") { type = NavType.StringType }, navArgument("tab") { type = NavType.StringType; defaultValue = "tasks" }),
                ) { ProjectScreen(it.arguments?.getString("projectId").orEmpty(), it.arguments?.getString("tab") ?: "tasks") }
                composable("task/{taskId}") { TaskDetailScreen(it.arguments?.getString("taskId").orEmpty()) }
                composable("files") { FilesScreen() }
                composable("quotes") { QuotesScreen() }
                composable("profile") { ProfileScreen(null) }
                composable("profile/{userId}") { ProfileScreen(it.arguments?.getString("userId")) }
                composable("quote/{quoteId}") { QuoteDetailScreen(it.arguments?.getString("quoteId").orEmpty()) }
                composable("customers") { CustomersScreen() }
                composable("meetings") { MeetingsScreen() }
                composable("meeting/{meetingId}") { MeetingDetailScreen(it.arguments?.getString("meetingId").orEmpty()) }
                composable("performance?tab={tab}", arguments = listOf(navArgument("tab") { type = NavType.StringType; defaultValue = "initiatives" })) {
                    PerformanceScreen(it.arguments?.getString("tab") ?: "initiatives")
                }
                composable("analytics?tab={tab}", arguments = listOf(navArgument("tab") { type = NavType.StringType; defaultValue = "kpi" })) {
                    AnalyticsScreen(it.arguments?.getString("tab") ?: "kpi")
                }
                composable(
                    "kpi-sheet/{memberId}?month={month}",
                    arguments = listOf(navArgument("memberId") { type = NavType.StringType }, navArgument("month") { type = NavType.StringType; defaultValue = "" }),
                ) { KpiSheetScreen(it.arguments?.getString("memberId").orEmpty(), it.arguments?.getString("month").orEmpty()) }
                composable("org?tab={tab}", arguments = listOf(navArgument("tab") { type = NavType.StringType; defaultValue = "chart" })) {
                    OrgScreen(it.arguments?.getString("tab") ?: "chart")
                }
                composable("member/{memberId}") { MemberBreakdownScreen(it.arguments?.getString("memberId").orEmpty()) }
                composable("settings") { SettingsScreen() }
                composable("settings/{section}") { SettingsSectionScreen(it.arguments?.getString("section").orEmpty()) }
                composable("whats-new") { WhatsNewScreen() }
                composable("workspaces") { WorkspacePickerScreen(currentId = workspaceId, onBack = { nav.back() }, onPicked = { nav.tab("home") }) }
            }
        }
        }
        if (menuOpen) WorkspaceMenuSheet(onDismiss = { menuOpen = false })
    }
    }
}

private data class MenuItem(val route: String, val label: Int, val icon: ImageVector, val hue: (com.kairso.app.ui.theme.KColors) -> Hue)

/** Everything that doesn't fit the five tabs: the mobile stand-in for the web sidebar. */
@Composable
private fun WorkspaceMenuSheet(onDismiss: () -> Unit) {
    val nav = LocalNav.current
    val ws = LocalWorkspace.current
    var confirmSignOut by remember { mutableStateOf(false) }
    val work = listOf(
        MenuItem("projects", R.string.nav_projects, Solar.Widget) { it.blue },
        MenuItem("files", R.string.nav_files, Solar.Folder) { it.cyan },
        MenuItem("meetings", R.string.nav_meetings, Solar.Document) { it.teal },
    )
    val business = listOf(
        MenuItem("quotes", R.string.nav_quotes, Solar.Bill) { it.green },
        MenuItem("customers", R.string.nav_customers, Solar.UsersTwo) { it.amber },
    )
    val workspace = listOf(
        MenuItem("performance", R.string.nav_initiatives, Solar.Lightbulb) { it.pink },
        MenuItem("analytics", R.string.nav_analytics, Solar.GraphUp) { it.violet },
        MenuItem("org", R.string.nav_org, Solar.Routing) { it.teal },
        MenuItem("settings/members", R.string.nav_members, Solar.UsersGroup) { it.orange },
        MenuItem("settings", R.string.nav_settings, Solar.Settings) { it.blue },
        MenuItem("whats-new", R.string.nav_whats_new, Solar.Stars) { it.rose },
    )
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.verticalScroll(rememberScrollState()).navigationBarsPadding()) {
            ListRow(
                ws.workspace?.name.orEmpty(),
                leading = { Avatar(ws.workspace?.name, url = ws.workspace?.avatar, size = 40.dp, seed = ws.id) },
                trailing = { Icon(Solar.Transfer, stringResource(R.string.nav_switch_workspace), tint = K.colors.inkFaint) },
                onClick = { onDismiss(); nav.go("workspaces") },
            )
            ListRow(
                ws.me?.name.orEmpty(),
                subtitle = stringResource(R.string.settings_profile),
                leading = { Avatar(ws.me?.name, url = ws.me?.avatar, size = 40.dp) },
                onClick = { onDismiss(); nav.profile() },
            )
            UpdateRow()
            KDivider()
            listOf(R.string.nav_section_work to work, R.string.nav_section_business to business, R.string.nav_section_workspace to workspace).forEach { (title, items) ->
                Text(stringResource(title).uppercase(), style = MaterialTheme.typography.labelMedium, color = K.colors.inkFaint, modifier = Modifier.padding(start = 16.dp, top = 14.dp, bottom = 4.dp))
                items.forEach { m ->
                    ListRow(stringResource(m.label), leading = { IconTile(m.icon, m.hue(K.colors), 30.dp) }, onClick = { onDismiss(); nav.go(m.route) })
                }
            }
            KDivider(Modifier.padding(top = 8.dp))
            ListRow(
                stringResource(R.string.nav_sign_out),
                leading = { Icon(Solar.Logout, null, tint = K.colors.danger) },
                onClick = { confirmSignOut = true },
            )
            Spacer(Modifier.size(8.dp))
        }
    }
    if (confirmSignOut) SignOutDialog { confirmSignOut = false }
}

/** Asks, then signs out of this device. */
@Composable
fun SignOutDialog(onDismiss: () -> Unit) {
    val app = LocalApp.current
    val scope = rememberCoroutineScope()
    ConfirmDialog(
        text = stringResource(R.string.nav_sign_out_confirm),
        confirmLabel = stringResource(R.string.nav_sign_out),
        onDismiss = onDismiss,
        onConfirm = {
            scope.launch {
                app.push.unregister()
                app.auth.signOut()
            }
        },
    )
}

/** The user's own avatar, opening their profile: one tap from every tab root. */
@Composable
fun ProfileButton() {
    val nav = LocalNav.current
    val me = LocalWorkspace.current.me
    val label = androidx.compose.ui.res.stringResource(com.kairso.app.R.string.settings_profile)
    androidx.compose.material3.IconButton(onClick = { nav.profile() }) {
        Avatar(me?.name, url = me?.avatar, size = 30.dp, modifier = Modifier.clearAndSetSemantics { contentDescription = label })
    }
}

@Composable
fun MenuButton() {
    val nav = LocalNav.current
    val ws = LocalWorkspace.current
    val update by LocalApp.current.updater.available.collectAsState()
    androidx.compose.material3.IconButton(onClick = nav.openMenu) {
        Box {
            Avatar(ws.workspace?.name, url = ws.workspace?.avatar, size = 30.dp, seed = ws.id)
            update?.let { UpdateDot(it.versionName, Modifier.align(Alignment.TopEnd).offset(x = 3.dp, y = (-3).dp)) }
        }
    }
}
