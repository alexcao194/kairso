package com.kairso.app.data

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.content.pm.PackageManager
import android.location.Location
import android.location.LocationManager
import android.net.wifi.WifiManager
import android.os.Build
import androidx.core.content.ContextCompat
import com.kairso.app.data.api.generated.AttendanceCheckRequest
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.coroutines.resume

fun hasLocationPermission(context: Context) =
    ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED ||
        ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED

/** One fresh fix (or the last known one) from the platform location service. */
@SuppressLint("MissingPermission")
suspend fun currentLocation(context: Context): Location? {
    if (!hasLocationPermission(context)) return null
    val lm = context.getSystemService(LocationManager::class.java)
    val provider = listOf(LocationManager.GPS_PROVIDER, LocationManager.NETWORK_PROVIDER).firstOrNull { lm.isProviderEnabled(it) }
        ?: return null
    val fresh = if (Build.VERSION.SDK_INT >= 30) {
        withTimeoutOrNull(10_000) {
            suspendCancellableCoroutine<Location?> { cont ->
                lm.getCurrentLocation(provider, null, context.mainExecutor) { cont.resume(it) }
            }
        }
    } else null
    return fresh ?: lm.getLastKnownLocation(provider) ?: lm.getLastKnownLocation(LocationManager.NETWORK_PROVIDER)
}

/** SSID and BSSID of the connected Wi-Fi (needs location permission; blank when unknown). */
@Suppress("DEPRECATION")
fun currentWifi(context: Context): Pair<String?, String?> {
    val info = context.applicationContext.getSystemService(WifiManager::class.java)?.connectionInfo ?: return null to null
    val bssid = info.bssid?.takeIf { it != "02:00:00:00:00:00" }
    val ssid = info.ssid?.trim('"')?.takeIf { it != "<unknown ssid>" }
    return ssid to bssid
}

/** Body for check-in/out and status: where the device is and which Wi-Fi it is on. */
suspend fun attendanceCheckBody(context: Context): AttendanceCheckRequest {
    val loc = currentLocation(context)
    val (ssid, bssid) = currentWifi(context)
    return AttendanceCheckRequest(latitude = loc?.latitude, longitude = loc?.longitude, wifiSSID = ssid, wifiBSSID = bssid)
}
