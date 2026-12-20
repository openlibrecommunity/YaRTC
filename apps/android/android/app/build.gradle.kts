import java.io.File

plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

// The release APK is signed with the key in YARTC_SIGNING_DIR, the same one the
// earlier Kotlin-only builds used, so that installed apps update in place.
// "go tool mage android:build" creates it on first use.
val signingDir = System.getenv("YARTC_SIGNING_DIR")?.let { File(it) }

// Release APKs ship non-debuggable so a stolen device cannot attach a debugger
// and read the live OAuth token / call config out of the process (issue #3).
// Set YARTC_DEBUG=1 to build a debuggable release for local diagnostics.
val debuggableRelease = System.getenv("YARTC_DEBUG") == "1"

android {
    namespace = "cc.schizoware.alicertc"
    compileSdk = flutter.compileSdkVersion
    // The NDK only strips the Go library here; mage passes the one it bound with.
    ndkVersion = System.getenv("ANDROID_NDK_VERSION") ?: flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        applicationId = "cc.schizoware.alicertc"
        minSdk = 29
        targetSdk = flutter.targetSdkVersion
        versionCode = flutter.versionCode
        versionName = flutter.versionName
        // mage sets YARTC_ANDROID_ABI to x86_64 for emulator builds.
        ndk { abiFilters += listOf(System.getenv("YARTC_ANDROID_ABI") ?: "arm64-v8a") }
    }

    signingConfigs {
        if (signingDir != null) {
            create("yartc") {
                storeFile = File(signingDir, "android-debug.keystore")
                storePassword = "android"
                keyAlias = "androiddebugkey"
                keyPassword = "android"
            }
        }
    }

    buildTypes {
        release {
            signingConfig = signingConfigs.findByName("yartc") ?: signingConfigs.getByName("debug")
            isMinifyEnabled = false
            isShrinkResources = false
            isDebuggable = debuggableRelease
        }
    }

    packaging {
        jniLibs { useLegacyPackaging = true }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

dependencies {
    // The Go core, built by "go tool mage android:core" (gomobile bind ./apps/android/core).
    implementation(files("libs/yartc-core.aar"))
}

flutter {
    source = "../.."
}
