package com.kairso.app.data.telemetry

import android.content.Context
import android.os.Bundle
import com.google.firebase.FirebaseApp
import com.google.firebase.analytics.FirebaseAnalytics
import com.google.firebase.crashlytics.FirebaseCrashlytics

/**
 * Crash reports (Crashlytics) and usage analytics (GA4 through Firebase Analytics).
 *
 * Both need app/google-services.json; without it Firebase isn't initialised and every call here
 * is a no-op, so local builds work as before. Only opaque IDs and event names are sent: no names,
 * emails or task content.
 */
object Telemetry {
    private var analytics: FirebaseAnalytics? = null
    private var crashlytics: FirebaseCrashlytics? = null

    fun init(context: Context) {
        if (FirebaseApp.getApps(context).isEmpty()) return
        analytics = FirebaseAnalytics.getInstance(context)
        crashlytics = FirebaseCrashlytics.getInstance().apply {
            // Debug builds don't send crashes, so development noise stays out of the dashboard.
            isCrashlyticsCollectionEnabled = !com.kairso.app.BuildConfig.DEBUG
        }
    }

    /** Logs a product event; [name] is snake_case. */
    fun event(name: String, vararg params: Pair<String, String>) {
        analytics?.logEvent(name, Bundle().apply { params.forEach { (k, v) -> putString(k, v) } })
    }

    /** Ties crashes and events to the signed-in user's opaque ID (null when signed out). */
    fun setUser(userId: String?) {
        analytics?.setUserId(userId)
        crashlytics?.setUserId(userId ?: "")
    }

    /** Records a handled error that still deserves attention. */
    fun recordError(t: Throwable) {
        crashlytics?.recordException(t)
    }
}
