package com.kairso.app.data.push

import android.Manifest
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import com.google.firebase.FirebaseApp
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import com.kairso.app.BuildConfig
import com.kairso.app.MainActivity
import com.kairso.app.R
import com.kairso.app.container
import com.kairso.app.data.api.generated.KairsoApi
import com.kairso.app.data.api.generated.RegisterDeviceRequest
import com.kairso.app.data.api.generated.UnregisterDeviceRequest
import com.kairso.app.data.realtime.Topic
import com.kairso.app.data.session.SessionStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.tasks.await
import java.util.Locale

/**
 * Registers this device's FCM token with `POST /v1/devices` so the server can
 * push notifications. Push needs the real app/google-services.json; without it
 * this is a no-op and the app relies on the realtime socket while open.
 */
class PushRegistrar(private val context: Context, private val api: KairsoApi, private val session: SessionStore) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var lastToken: String? = null

    val isAvailable get() = BuildConfig.HAS_FIREBASE_CONFIG && FirebaseApp.getApps(context).isNotEmpty()

    /**
     * Makes sure the server has this device's token. FCM creates the token at first launch, before
     * sign-in, and only reports it again when it changes: waiting for onRegistered after signing in
     * meant the server never got it, so nothing was pushed while the app was closed. Ask for the
     * current token explicitly instead.
     */
    fun register() {
        if (!isAvailable || !session.current.isSignedIn) return
        scope.launch {
            runCatching { FirebaseMessaging.getInstance().register().await() }
            val token = runCatching { FirebaseMessaging.getInstance().token.await() }.getOrNull() ?: lastToken
            token?.let(::send)
        }
    }

    fun send(token: String) {
        // Keep it even when signed out: register() sends it after sign-in.
        lastToken = token
        if (!session.current.isSignedIn) return
        scope.launch {
            runCatching { api.registerDevice(RegisterDeviceRequest(token = token, platform = "android", locale = Locale.getDefault().language)) }
        }
    }

    /** Called before signing out, while the bearer token still works. */
    suspend fun unregister() {
        val token = lastToken ?: return
        runCatching { api.unregisterDevice(UnregisterDeviceRequest(token = token)) }
        lastToken = null
    }

    companion object {
        const val CHANNEL_ID = "kairso_default"
        const val EXTRA_DATA = "kairso_push_data"
    }
}

// FCM 26 delivers tokens to onRegistered (onNewToken is deprecated); lint predates that.
@android.annotation.SuppressLint("MissingFirebaseInstanceTokenRefresh")
class KairsoMessagingService : FirebaseMessagingService() {
    override fun onRegistered(token: String) {
        applicationContext.container.push.send(token)
    }

    @Deprecated("Superseded by onRegistered in FCM 26; still delivered on some paths.")
    override fun onNewToken(token: String) {
        applicationContext.container.push.send(token)
    }

    override fun onMessageReceived(message: RemoteMessage) {
        val app = applicationContext.container
        app.realtime.invalidate(Topic.NOTIFICATIONS)
        val title = message.notification?.title ?: message.data["title"] ?: return
        val body = message.notification?.body ?: message.data["body"].orEmpty()
        if (ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED &&
            android.os.Build.VERSION.SDK_INT >= 33
        ) return
        val intent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
            message.data.forEach { (k, v) -> putExtra("push_$k", v) }
        }
        val pi = PendingIntent.getActivity(this, message.messageId.hashCode(), intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val n = NotificationCompat.Builder(this, PushRegistrar.CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(body))
            .setAutoCancel(true)
            .setContentIntent(pi)
            .build()
        NotificationManagerCompat.from(this).notify(message.messageId.hashCode(), n)
    }
}
