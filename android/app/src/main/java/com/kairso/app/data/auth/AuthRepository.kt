package com.kairso.app.data.auth

import com.kairso.app.data.telemetry.Telemetry
import android.app.Activity
import android.content.Context
import androidx.credentials.CredentialManager
import androidx.credentials.CustomCredential
import androidx.credentials.GetCredentialRequest
import androidx.credentials.exceptions.NoCredentialException
import com.google.android.libraries.identity.googleid.GetSignInWithGoogleOption
import com.google.android.libraries.identity.googleid.GoogleIdTokenCredential
import com.google.firebase.FirebaseApp
import com.google.firebase.auth.FirebaseAuth
import com.google.firebase.auth.GoogleAuthProvider
import com.google.firebase.auth.OAuthProvider
import com.kairso.app.BuildConfig
import com.kairso.app.data.api.ApiException
import com.kairso.app.data.api.generated.ChangePasswordRequest
import com.kairso.app.data.api.generated.FirebaseLoginRequest
import com.kairso.app.data.api.generated.ForgotPasswordRequest
import com.kairso.app.data.api.generated.KairsoApi
import com.kairso.app.data.api.generated.LoginResponse
import com.kairso.app.data.api.generated.MethodsResponse
import com.kairso.app.data.api.generated.PasswordLoginRequest
import com.kairso.app.data.api.generated.SetPasswordRequest
import com.kairso.app.data.api.generated.SignUpRequest
import com.kairso.app.data.session.SessionStore
import kotlinx.coroutines.tasks.await

/** What a sign-in led to. */
sealed interface SignInStep {
    data object Done : SignInStep
    /** The account has no Kairso password yet: choose one with this one-time token to get in. */
    data class NewPassword(val token: String) : SignInStep
    /** Finish from the link sent by email. */
    data object EmailSent : SignInStep
}

/**
 * Signs in with a Kairso email and password, or with Google or Apple through Firebase
 * when the server has it (the Firebase ID token is traded for Kairso's own JWT pair).
 */
class AuthRepository(
    private val context: Context,
    private val api: KairsoApi,
    private val session: SessionStore,
    private val rest: FirebaseRest,
) {
    /** The Firebase SDK, when app/google-services.json was present at build time; else sign-in goes through [rest]. */
    private val auth: FirebaseAuth? by lazy {
        if (!BuildConfig.HAS_FIREBASE_CONFIG) null
        else runCatching {
            if (FirebaseApp.getApps(context).isEmpty()) FirebaseApp.initializeApp(context)
            FirebaseAuth.getInstance()
        }.getOrNull()
    }

    /** What the current server offers for sign-in. Servers from before Kairso passwords only know Firebase. */
    suspend fun methods(): MethodsResponse = try {
        api.signInMethods()
    } catch (e: ApiException) {
        if (e.status != 404) throw e
        MethodsResponse(emailReset = false, firebase = true, setupRequired = false)
    }

    suspend fun signInWithEmail(email: String, password: String): SignInStep {
        try {
            return finish(api.loginWithPassword(PasswordLoginRequest(email.trim(), password)))
        } catch (e: ApiException) {
            // Accounts from before Kairso passwords: check with Firebase one last time. The server
            // then asks for a new password instead of starting a session.
            if (e.status !in setOf(401, 404) || methods().firebase != true) throw e
        }
        val a = auth ?: return exchange(rest.signIn(email.trim(), password))
        val cred = a.signInWithEmailAndPassword(email.trim(), password).await()
        val step = exchange(cred.user?.getIdToken(true)?.await()?.token)
        runCatching { a.signOut() }
        return step
    }

    suspend fun signUpWithEmail(email: String, password: String, setupCode: String?): SignInStep =
        finish(api.registerWithPassword(SignUpRequest(email = email.trim(), password = password, setupCode = setupCode?.trim()?.ifBlank { null })))

    /** Emails a reset link; the link opens the web app. */
    suspend fun sendPasswordReset(email: String) = api.forgotPassword(ForgotPasswordRequest(email.trim()))

    /** Finishes [SignInStep.NewPassword]. */
    suspend fun setPassword(token: String, newPassword: String): SignInStep =
        finish(api.setPassword(SetPasswordRequest(newPassword = newPassword, token = token)))

    /** Changes the password, or adds one; this device keeps its session. */
    suspend fun changePassword(current: String?, newPassword: String) {
        val res = api.changePassword(ChangePasswordRequest(currentPassword = current?.ifEmpty { null }, newPassword = newPassword))
        res.accessToken?.let { session.setTokens(it, res.refreshToken) }
    }

    /**
     * Google through Credential Manager, then into Firebase with the Google ID token.
     * The account bottom sheet (GetGoogleIdOption) comes first: it can be swiped or tapped away.
     * The full-screen "Sign in with Google" chooser had no close button and on some phones Back
     * didn't leave it, so it is only the fallback when the device has no Google account to list.
     */
    suspend fun signInWithGoogle(activity: Activity): SignInStep {
        val manager = CredentialManager.create(activity)
        val sheet = com.google.android.libraries.identity.googleid.GetGoogleIdOption.Builder()
            .setServerClientId(BuildConfig.GOOGLE_WEB_CLIENT_ID)
            .setFilterByAuthorizedAccounts(false)
            .setAutoSelectEnabled(false)
            .build()
        val result = try {
            manager.getCredential(activity, GetCredentialRequest(listOf(sheet)))
        } catch (e: NoCredentialException) {
            try {
                val chooser = GetSignInWithGoogleOption.Builder(BuildConfig.GOOGLE_WEB_CLIENT_ID).build()
                manager.getCredential(activity, GetCredentialRequest(listOf(chooser)))
            } catch (e2: NoCredentialException) {
                throw SignInException(SignInException.Reason.NoGoogleAccount, e2)
            }
        }
        val c = result.credential
        if (c !is CustomCredential || c.type != GoogleIdTokenCredential.TYPE_GOOGLE_ID_TOKEN_CREDENTIAL) {
            throw ApiException(0, "Unexpected credential type")
        }
        val google = GoogleIdTokenCredential.createFrom(c.data)
        val a = auth ?: return exchange(rest.signInWithIdp("google.com", google.idToken))
        val cred = a.signInWithCredential(GoogleAuthProvider.getCredential(google.idToken, null)).await()
        return exchange(cred.user?.getIdToken(true)?.await()?.token)
    }

    /** Sign in with Apple via Firebase's web flow (Custom Tab); needs the Firebase SDK config. */
    suspend fun signInWithApple(activity: Activity): SignInStep {
        val provider = OAuthProvider.newBuilder("apple.com").setScopes(listOf("email", "name")).build()
        val a = auth ?: throw ApiException(0, "Sign in with Apple needs app/google-services.json")
        val cred = (a.pendingAuthResult ?: a.startActivityForSignInWithProvider(activity, provider)).await()
        return exchange(cred.user?.getIdToken(true)?.await()?.token)
    }

    /** A pasted personal API key (`ksk_…`) or an access token copied from the web app. */
    fun signInWithToken(raw: String) {
        val t = raw.trim()
        if (t.startsWith("ksk_")) session.setApiKey(t) else session.setTokens(t, null)
    }

    private suspend fun exchange(idToken: String?): SignInStep {
        val token = idToken ?: throw ApiException(0, "Firebase returned no ID token")
        return finish(api.loginWithFirebase(FirebaseLoginRequest(idToken = token, passwordSetup = true)))
    }

    private fun finish(res: LoginResponse): SignInStep {
        res.passwordToken?.ifBlank { null }?.let { return SignInStep.NewPassword(it) }
        if (res.emailSent == true) return SignInStep.EmailSent
        session.setTokens(res.accessToken ?: throw ApiException(0, "No access token"), res.refreshToken)
        Telemetry.setUser(res.user?.id)
        Telemetry.event("login")
        return SignInStep.Done
    }

    fun signOut() {
        runCatching { auth?.signOut() }
        Telemetry.setUser(null)
        session.signOut()
    }
}

/** A sign-in failure the login screen explains in its own words. */
class SignInException(val reason: Reason, cause: Throwable? = null) : Exception(reason.name, cause) {
    enum class Reason { NoGoogleAccount }
}
