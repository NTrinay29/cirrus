plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "app.cirrus"
    compileSdk = 35

    defaultConfig {
        applicationId = "app.cirrus"
        minSdk = 26 // Android 8.0
        targetSdk = 35
        versionCode = (project.findProperty("cirrusVersionCode") as String?)?.toInt() ?: 1
        versionName = (project.findProperty("cirrusVersion") as String?) ?: "0.1.0"
        ndk {
            // The Go server is bundled as lib/<abi>/libcirrus.so (see README).
            abiFilters += listOf("arm64-v8a", "armeabi-v7a", "x86_64")
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            // Signed with the debug key so the APK can be sideloaded right
            // away. Use your own keystore before publishing anywhere.
            signingConfig = signingConfigs.getByName("debug")
        }
    }

    packaging {
        jniLibs {
            // Extract native libs to disk: the server binary is executed
            // directly from nativeLibraryDir, the one app folder Android
            // still allows executing from.
            useLegacyPackaging = true
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
}
