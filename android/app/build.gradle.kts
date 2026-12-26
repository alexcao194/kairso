import java.util.Properties

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

// Firebase reads app/google-services.json (needed for push and Sign in with Apple).
// Without it the app still builds and runs: email and Google sign-in go through
// the Firebase Auth REST API with the project's public web API key (see README).
val hasFirebaseConfig = file("google-services.json").exists()
if (hasFirebaseConfig) {
    apply(plugin = libs.plugins.google.services.get().pluginId)
    // Uploads the R8 mapping file on release builds so Crashlytics stack traces are readable.
    apply(plugin = libs.plugins.firebase.crashlytics.get().pluginId)
}

// Release signing reads android/keystore.properties (not committed):
// storeFile, storePassword, keyAlias, keyPassword.
val keystoreProps = Properties().apply {
    rootProject.file("keystore.properties").takeIf { it.exists() }?.inputStream()?.use { load(it) }
}

android {
    namespace = "com.kairso.app"
    compileSdk {
        version = release(37) { minorApiLevel = 2 }
    }

    defaultConfig {
        applicationId = "com.kairso.app"
        minSdk = 26
        targetSdk = 37
        versionCode = 41
        versionName = "2.10.1"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"

        // Default server; users can point the app at a self-hosted Kairso on the sign-in screen.
        buildConfigField("String", "DEFAULT_SERVER_URL", "\"https://app.kairso.com\"")
        // OAuth web client ID of the Firebase project, used by Google sign-in.
        buildConfigField(
            "String", "GOOGLE_WEB_CLIENT_ID",
            "\"${providers.gradleProperty("kairso.googleWebClientId").getOrElse("626351558175-md9sie4jo4duhjqvk3smhi14dohpp5c8.apps.googleusercontent.com")}\"",
        )
        buildConfigField("boolean", "HAS_FIREBASE_CONFIG", hasFirebaseConfig.toString())
        // Public web API key of the Firebase project (the hosted Kairso's by default),
        // used for REST sign-in when app/google-services.json is missing.
        buildConfigField(
            "String", "FIREBASE_API_KEY",
            "\"${providers.gradleProperty("kairso.firebaseApiKey").getOrElse("AIzaSyAMf5IWMDzIyl2-OiNEyPymJrL-EHnRC-k")}\"",
        )
    }

    signingConfigs {
        if (keystoreProps.getProperty("storeFile") != null) {
            create("release") {
                storeFile = rootProject.file(keystoreProps.getProperty("storeFile"))
                storePassword = keystoreProps.getProperty("storePassword")
                keyAlias = keystoreProps.getProperty("keyAlias")
                keyPassword = keystoreProps.getProperty("keyPassword")
            }
        }
    }

    buildTypes {
        release {
            signingConfigs.findByName("release")?.let { signingConfig = it }
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    buildFeatures {
        compose = true
        buildConfig = true
    }
    androidResources {
        generateLocaleConfig = true
    }
}

kotlin {
    jvmToolchain(17)
    compilerOptions {
        optIn.addAll(
            "androidx.compose.material3.ExperimentalMaterial3Api",
            "androidx.compose.foundation.layout.ExperimentalLayoutApi",
        )
    }
}

dependencies {
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.process)
    implementation(libs.androidx.navigation.compose)
    implementation(libs.androidx.datastore.preferences)

    implementation(platform(libs.compose.bom))
    implementation(libs.compose.ui)
    implementation(libs.compose.ui.tooling.preview)
    implementation(libs.compose.material3)
    implementation(libs.compose.material3.navigation.suite)
    implementation(libs.compose.material.icons)
    debugImplementation(libs.compose.ui.tooling)

    implementation(libs.kotlinx.serialization.json)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.kotlinx.coroutines.play.services)
    implementation(libs.okhttp)
    implementation(libs.coil.compose)
    implementation(libs.coil.network.okhttp)

    implementation(platform(libs.firebase.bom))
    implementation(libs.firebase.auth)
    implementation(libs.firebase.messaging)
    implementation(libs.firebase.crashlytics)
    implementation(libs.firebase.analytics)
    implementation(libs.androidx.credentials)
    implementation(libs.androidx.credentials.play.services)
    implementation(libs.googleid)

    testImplementation(libs.junit)
}
