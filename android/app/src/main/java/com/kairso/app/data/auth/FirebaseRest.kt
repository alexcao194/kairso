package com.kairso.app.data.auth

import com.kairso.app.BuildConfig
import com.kairso.app.data.api.ApiException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody

/**
 * Firebase Authentication over its REST API (Identity Toolkit), used when the
 * build has no google-services.json. Needs only the project's public web API
 * key and returns the same Firebase ID token the SDK would.
 */
class FirebaseRest(private val okHttp: OkHttpClient) {
    private val json = Json { ignoreUnknownKeys = true }

    private suspend fun call(method: String, body: Map<String, Any>): String? = withContext(Dispatchers.IO) {
        val payload = JsonObject(body.mapValues { (_, v) -> if (v is Boolean) JsonPrimitive(v) else JsonPrimitive(v.toString()) }).toString()
        val req = Request.Builder()
            .url("https://identitytoolkit.googleapis.com/v1/accounts:$method?key=${BuildConfig.FIREBASE_API_KEY}")
            .post(payload.toRequestBody("application/json".toMediaType()))
            .build()
        okHttp.newCall(req).execute().use { r ->
            val text = r.body.string()
            val obj = runCatching { json.parseToJsonElement(text).jsonObject }.getOrNull()
            if (!r.isSuccessful) {
                val msg = obj?.get("error")?.jsonObject?.get("message")?.jsonPrimitive?.content ?: "Firebase error"
                // e.g. INVALID_LOGIN_CREDENTIALS, EMAIL_EXISTS : turned into readable text by loginErrorMessage.
                throw ApiException(r.code, msg.substringBefore(' '))
            }
            obj?.get("idToken")?.jsonPrimitive?.content
        }
    }

    suspend fun signIn(email: String, password: String): String =
        call("signInWithPassword", mapOf("email" to email, "password" to password, "returnSecureToken" to true)) ?: throw ApiException(0, "No ID token")

    suspend fun signUp(email: String, password: String): String {
        val token = call("signUp", mapOf("email" to email, "password" to password, "returnSecureToken" to true)) ?: throw ApiException(0, "No ID token")
        runCatching { call("sendOobCode", mapOf("requestType" to "VERIFY_EMAIL", "idToken" to token)) }
        return token
    }

    suspend fun sendPasswordReset(email: String) {
        call("sendOobCode", mapOf("requestType" to "PASSWORD_RESET", "email" to email))
    }

    /** Sign in with an identity provider's ID token (google.com, apple.com). */
    suspend fun signInWithIdp(provider: String, idToken: String): String =
        call(
            "signInWithIdp",
            mapOf("postBody" to "id_token=$idToken&providerId=$provider", "requestUri" to "http://localhost", "returnIdpCredential" to true, "returnSecureToken" to true),
        ) ?: throw ApiException(0, "No ID token")
}
