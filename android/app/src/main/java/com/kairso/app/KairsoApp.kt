package com.kairso.app

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import coil3.ImageLoader
import coil3.PlatformContext
import coil3.SingletonImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import com.kairso.app.data.api.ApiClient
import com.kairso.app.data.api.generated.KairsoApi
import com.kairso.app.data.auth.AuthRepository
import com.kairso.app.data.push.PushRegistrar
import com.kairso.app.data.realtime.Realtime
import com.kairso.app.data.session.SessionStore
import com.kairso.app.data.telemetry.Telemetry
import com.kairso.app.data.update.AppUpdater
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import java.util.UUID
import java.util.concurrent.TimeUnit

/** Everything the app shares, built once per process. */
class AppContainer(context: Context) {
    val connId: String = UUID.randomUUID().toString().replace("-", "")
    val json = Json {
        ignoreUnknownKeys = true
        explicitNulls = false
        coerceInputValues = true
        isLenient = true
    }
    val okHttp: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(20, TimeUnit.SECONDS)
        .readTimeout(60, TimeUnit.SECONDS)
        .pingInterval(25, TimeUnit.SECONDS)
        .build()
    val session = SessionStore(context)
    val client = ApiClient(session, okHttp, json, connId) { context.getString(R.string.lang_code) }
    val api = KairsoApi(client)
    val auth = AuthRepository(context, api, session, com.kairso.app.data.auth.FirebaseRest(okHttp))
    val realtime = Realtime(session, okHttp, connId)
    val push = PushRegistrar(context, api, session)
    val updater = AppUpdater(context, okHttp, json)
}

class KairsoApp : Application(), SingletonImageLoader.Factory {
    lateinit var container: AppContainer
        private set

    override fun onCreate() {
        super.onCreate()
        container = AppContainer(this)
        Telemetry.init(this)
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(
            NotificationChannel(PushRegistrar.CHANNEL_ID, getString(R.string.push_channel_name), NotificationManager.IMPORTANCE_DEFAULT)
                .apply { description = getString(R.string.push_channel_desc) },
        )
    }

    override fun newImageLoader(context: PlatformContext): ImageLoader =
        ImageLoader.Builder(context)
            .components { add(OkHttpNetworkFetcherFactory(callFactory = { container.okHttp })) }
            .build()
}

val Context.container: AppContainer get() = (applicationContext as KairsoApp).container
