package com.kairso.app.feature.auth

import com.kairso.app.ui.icons.Solar
import android.app.Activity
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.filled.Key
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.foundation.layout.width
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.OutlinedButton
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.Email
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedSecureTextField
import androidx.compose.material3.OutlinedTextField
import androidx.compose.foundation.text.input.TextObfuscationMode
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.kairso.app.R
import com.kairso.app.ui.components.FormDialog
import com.kairso.app.ui.components.FormField
import com.kairso.app.ui.components.LocalApp
import com.kairso.app.ui.components.LocalSnackbar
import com.kairso.app.data.api.generated.MethodsResponse
import com.kairso.app.data.auth.SignInStep
import com.kairso.app.ui.components.PrimaryButton
import androidx.compose.foundation.text.input.clearText
import androidx.compose.runtime.LaunchedEffect
import kotlinx.coroutines.launch

@Composable
fun LoginScreen() {
    val app = LocalApp.current
    val ctx = LocalContext.current
    val res = LocalResources.current
    val activity = ctx as Activity
    val scope = rememberCoroutineScope()
    val snackbar = LocalSnackbar.current
    val session by app.session.state.collectAsState()

    var register by remember { mutableStateOf(false) }
    var email by remember { mutableStateOf("") }
    val passwordState = rememberTextFieldState()
    val confirmState = rememberTextFieldState()
    val password = passwordState.text.toString()
    val confirm = confirmState.text.toString()
    var showPw by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    // Set when the account must choose a Kairso password before it can get in.
    var passwordToken by remember { mutableStateOf<String?>(null) }
    var oldPassword by remember { mutableStateOf("") }
    var setupCode by remember { mutableStateOf("") }
    var methods by remember { mutableStateOf<MethodsResponse?>(null) }
    LaunchedEffect(session.serverUrl) {
        methods = null
        methods = runCatching { app.auth.methods() }.getOrNull()
    }
    var tokenDialog by remember { mutableStateOf(false) }
    var serverDialog by remember { mutableStateOf(false) }

    fun attempt(block: suspend () -> Unit) {
        error = null
        busy = true
        scope.launch {
            try {
                block()
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Throwable) {
                error = loginErrorMessage(res, e)
            } finally {
                busy = false
            }
        }
    }

    /** Moves on from a sign-in; a finished one leaves this screen by itself. */
    suspend fun settle(step: SignInStep) {
        when (step) {
            SignInStep.Done -> Unit
            is SignInStep.NewPassword -> {
                oldPassword = password
                passwordState.clearText()
                confirmState.clearText()
                passwordToken = step.token
            }
            SignInStep.EmailSent -> snackbar.showSnackbar(res.getString(R.string.login_check_email, email.trim()))
        }
    }

    Scaffold(snackbarHost = { SnackbarHost(snackbar) }) { pad ->
        Box(Modifier.fillMaxSize().padding(pad).imePadding(), contentAlignment = Alignment.TopCenter) {
            Column(
                Modifier
                    .widthIn(max = 440.dp)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .systemBarsPadding()
                    .padding(horizontal = 24.dp, vertical = 32.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                Box(
                    Modifier.align(Alignment.CenterHorizontally).size(64.dp).clip(MaterialTheme.shapes.large).background(Color(0xFF1B3A87)),
                    contentAlignment = Alignment.Center,
                ) {
                    Image(painterResource(R.drawable.ic_logo_mark), null, Modifier.size(56.dp))
                }
                passwordToken?.let { token ->
                    NewPasswordForm(
                        passwordState, confirmState, busy, error,
                        onSubmit = {
                            when {
                                password.length < 8 -> error = res.getString(R.string.login_pw_too_short)
                                password == oldPassword -> error = res.getString(R.string.login_new_pw_same)
                                password != confirm -> error = res.getString(R.string.login_pw_mismatch)
                                else -> attempt { app.auth.setPassword(token, password) }
                            }
                        },
                        onCancel = {
                            passwordToken = null
                            oldPassword = ""
                            passwordState.clearText()
                            confirmState.clearText()
                            error = null
                        },
                    )
                    return@Column
                }
                Text(
                    stringResource(if (register) R.string.login_register_title else R.string.login_title),
                    style = MaterialTheme.typography.headlineMedium, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth(),
                )
                Text(
                    stringResource(R.string.login_subtitle), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(8.dp))

                if (methods?.firebase == true) {
                    // Social sign-in first: one tap, same size and shape.
                    OutlinedButton(
                        onClick = { attempt { settle(app.auth.signInWithGoogle(activity)) } }, enabled = !busy,
                        modifier = Modifier.fillMaxWidth().height(52.dp),
                    ) {
                        Image(painterResource(R.drawable.ic_google_g), null, Modifier.size(18.dp))
                        Spacer(Modifier.width(12.dp))
                        Text(stringResource(R.string.login_google), color = MaterialTheme.colorScheme.onSurface)
                    }
                    OutlinedButton(
                        onClick = { attempt { settle(app.auth.signInWithApple(activity)) } }, enabled = !busy,
                        modifier = Modifier.fillMaxWidth().height(52.dp),
                    ) {
                        Text(stringResource(R.string.login_apple), color = MaterialTheme.colorScheme.onSurface)
                    }

                    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(vertical = 8.dp)) {
                        HorizontalDivider(Modifier.weight(1f))
                        Text(stringResource(R.string.login_or_email), Modifier.padding(horizontal = 12.dp), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        HorizontalDivider(Modifier.weight(1f))
                    }
                }

                OutlinedTextField(
                    email, { email = it }, label = { Text(stringResource(R.string.login_email)) }, singleLine = true,
                    leadingIcon = { Icon(Solar.Letter, null) },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email), modifier = Modifier.fillMaxWidth(),
                )
                OutlinedSecureTextField(
                    state = passwordState,
                    label = { Text(stringResource(R.string.login_password)) },
                    leadingIcon = { Icon(Solar.Lock, null) },
                    textObfuscationMode = if (showPw) TextObfuscationMode.Visible else TextObfuscationMode.RevealLastTyped,
                    trailingIcon = {
                        IconButton(onClick = { showPw = !showPw }) {
                            Icon(if (showPw) Solar.EyeClosed else Solar.Eye, stringResource(R.string.login_password))
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                )
                if (register) {
                    OutlinedSecureTextField(
                        state = confirmState,
                        label = { Text(stringResource(R.string.login_confirm_password)) },
                        leadingIcon = { Icon(Solar.Lock, null) },
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                if (register && methods?.setupRequired == true) {
                    OutlinedTextField(
                        setupCode, { setupCode = it }, label = { Text(stringResource(R.string.login_setup_code)) }, singleLine = true,
                        supportingText = { Text(stringResource(R.string.login_setup_code_hint)) },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password), modifier = Modifier.fillMaxWidth(),
                    )
                }
                error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) }

                PrimaryButton(
                    stringResource(if (register) R.string.login_sign_up else R.string.login_sign_in),
                    loading = busy,
                    modifier = Modifier.fillMaxWidth().height(52.dp),
                    onClick = {
                        when {
                            email.isBlank() || password.isBlank() -> error = res.getString(R.string.login_enter_credentials)
                            !register -> attempt { settle(app.auth.signInWithEmail(email, password)) }
                            password.length < 8 -> error = res.getString(R.string.login_pw_too_short)
                            password != confirm -> error = res.getString(R.string.login_pw_mismatch)
                            else -> attempt { settle(app.auth.signUpWithEmail(email, password, setupCode)) }
                        }
                    },
                )
                if (!register) TextButton(onClick = {
                    if (methods?.emailReset == false) error = res.getString(R.string.login_reset_ask_admin)
                    else if (email.isBlank()) error = res.getString(R.string.login_enter_email_first)
                    else attempt {
                        app.auth.sendPasswordReset(email)
                        snackbar.showSnackbar(res.getString(R.string.login_reset_sent, email.trim()))
                    }
                }, modifier = Modifier.align(Alignment.CenterHorizontally)) { Text(stringResource(R.string.login_forgot)) }

                Spacer(Modifier.height(8.dp))
                TextButton(onClick = { register = !register; error = null }, modifier = Modifier.align(Alignment.CenterHorizontally)) {
                    Text(stringResource(if (register) R.string.login_have_account else R.string.login_no_account))
                }
                Box(Modifier.align(Alignment.CenterHorizontally)) {
                    var moreOpen by remember { mutableStateOf(false) }
                    TextButton(onClick = { moreOpen = true }) {
                        Icon(Solar.MenuDots, null, Modifier.size(18.dp))
                        Spacer(Modifier.width(8.dp))
                        Text(stringResource(R.string.login_more_options), color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    DropdownMenu(moreOpen, { moreOpen = false }) {
                        DropdownMenuItem(
                            text = { Text(stringResource(R.string.login_token)) }, leadingIcon = { Icon(Solar.Key, null) },
                            onClick = { moreOpen = false; tokenDialog = true },
                        )
                        DropdownMenuItem(
                            text = { Text(stringResource(R.string.login_server) + " · " + session.serverUrl.removePrefix("https://")) },
                            leadingIcon = { Icon(Solar.Server2, null) },
                            onClick = { moreOpen = false; serverDialog = true },
                        )
                    }
                }
                Text(
                    stringResource(R.string.login_terms), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }

    if (tokenDialog) {
        FormDialog(
            title = stringResource(R.string.login_token),
            fields = listOf(FormField("t", stringResource(R.string.login_token_label), required = true, hint = stringResource(R.string.login_token_hint))),
            confirmLabel = stringResource(R.string.login_sign_in),
            onDismiss = { tokenDialog = false },
        ) { app.auth.signInWithToken(it.getValue("t")) }
    }
    if (serverDialog) {
        FormDialog(
            title = stringResource(R.string.login_server),
            fields = listOf(FormField("u", stringResource(R.string.common_url), session.serverUrl, keyboard = KeyboardType.Uri, required = true, hint = stringResource(R.string.login_server_hint))),
            onDismiss = { serverDialog = false },
        ) { v ->
            val url = v.getValue("u").let { if (it.startsWith("http")) it else "https://$it" }
            app.session.setServerUrl(url)
        }
    }
}

/** Accounts from before Kairso passwords choose a new one here before they get in. */
@Composable
private fun NewPasswordForm(
    passwordState: androidx.compose.foundation.text.input.TextFieldState,
    confirmState: androidx.compose.foundation.text.input.TextFieldState,
    busy: Boolean,
    error: String?,
    onSubmit: () -> Unit,
    onCancel: () -> Unit,
) {
    Text(stringResource(R.string.login_new_pw_title), style = MaterialTheme.typography.headlineMedium, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth())
    Text(
        stringResource(R.string.login_new_pw_desc), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant,
        textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth(),
    )
    OutlinedSecureTextField(state = passwordState, label = { Text(stringResource(R.string.password_new)) }, leadingIcon = { Icon(Solar.Lock, null) }, modifier = Modifier.fillMaxWidth())
    OutlinedSecureTextField(state = confirmState, label = { Text(stringResource(R.string.login_confirm_password)) }, leadingIcon = { Icon(Solar.Lock, null) }, modifier = Modifier.fillMaxWidth())
    error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) }
    PrimaryButton(stringResource(R.string.login_new_pw_submit), loading = busy, modifier = Modifier.fillMaxWidth().height(52.dp), onClick = onSubmit)
    TextButton(onClick = onCancel, enabled = !busy, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.common_cancel)) }
}

/**
 * Readable text for a sign-in failure, or null when the user cancelled.
 * Firebase answers a wrong password and a password-less (Google-only) account
 * with the same INVALID_LOGIN_CREDENTIALS, so the hint mentions both.
 */
fun loginErrorMessage(res: android.content.res.Resources, e: Throwable): String? {
    val api = e as? com.kairso.app.data.api.ApiException
    val code = api?.message.orEmpty()
    val id = when {
        e is androidx.credentials.exceptions.GetCredentialCancellationException -> return null
        e is com.kairso.app.data.auth.SignInException -> R.string.login_err_no_google
        e is com.google.firebase.auth.FirebaseAuthUserCollisionException || code == "EMAIL_EXISTS" -> R.string.login_err_email_exists
        e is com.google.firebase.auth.FirebaseAuthWeakPasswordException || code == "WEAK_PASSWORD" -> R.string.login_err_weak_password
        e is com.google.firebase.auth.FirebaseAuthInvalidUserException && e.errorCode == "ERROR_USER_DISABLED" || code == "USER_DISABLED" -> R.string.login_err_disabled
        e is com.google.firebase.auth.FirebaseAuthInvalidCredentialsException && e.errorCode == "ERROR_INVALID_EMAIL" || code == "INVALID_EMAIL" -> R.string.login_err_invalid_email
        e is com.google.firebase.auth.FirebaseAuthInvalidCredentialsException || e is com.google.firebase.auth.FirebaseAuthInvalidUserException ||
            code in setOf("INVALID_LOGIN_CREDENTIALS", "INVALID_PASSWORD", "EMAIL_NOT_FOUND") -> R.string.login_err_credentials
        e is com.google.firebase.FirebaseTooManyRequestsException || code == "TOO_MANY_ATTEMPTS_TRY_LATER" -> R.string.login_err_too_many
        e is com.google.firebase.FirebaseNetworkException || e is java.io.IOException -> R.string.login_err_network
        api?.status == 401 -> R.string.login_err_credentials
        api?.status == 409 -> R.string.login_err_email_exists
        api?.status == 410 -> R.string.login_err_link
        api?.status == 429 -> R.string.login_err_too_many
        // Kairso explains its own refusals (sign-up closed, wrong setup code…); Firebase sends a bare code.
        api != null && ' ' in code -> return code
        else -> return res.getString(R.string.login_failed, e.message ?: e.javaClass.simpleName)
    }
    return res.getString(id)
}
