plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

val keystorePath = System.getenv("ANDROID_KEYSTORE_PATH")
    ?: (project.findProperty("ANDROID_KEYSTORE_PATH") as String?)
val keystorePassword = System.getenv("ANDROID_KEYSTORE_PASSWORD")
    ?: (project.findProperty("ANDROID_KEYSTORE_PASSWORD") as String?)
val keyAliasName = System.getenv("ANDROID_KEY_ALIAS")
    ?: (project.findProperty("ANDROID_KEY_ALIAS") as String?)
// Named so it does not clash with SigningConfig.keyPassword inside create("release").
val signingKeyPassword = System.getenv("ANDROID_KEY_PASSWORD")
    ?: (project.findProperty("ANDROID_KEY_PASSWORD") as String?)
val hasReleaseKey = !keystorePath.isNullOrBlank() &&
    !keystorePassword.isNullOrBlank() &&
    !keyAliasName.isNullOrBlank() &&
    !signingKeyPassword.isNullOrBlank()

android {
    namespace = "app.jmcomic.reader.jm_comic_reader"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        // TODO: Specify your own unique Application ID (https://developer.android.com/studio/build/application-id.html).
        applicationId = "app.jmcomic.reader.jm_comic_reader"
        // You can update the following values to match your application needs.
        // For more information, see: https://flutter.dev/to/review-gradle-config.
        minSdk = flutter.minSdkVersion
        targetSdk = flutter.targetSdkVersion
        // Uses the version code from pubspec.yaml. When using split APKs, 1000 * ABI_VERSION
        // is added automatically by Flutter. (https://developer.android.com/studio/build/configure-apk-splits#configure-APK-versions)
        // You can force using the value of versionCode by specifying the `-P force-version-code-ignoring-abi=true`
        // flag during build.
        // pubspec version 2.3.0+23000 -> versionName 2.3.0, versionCode 23000
        versionCode = flutter.versionCode
        versionName = flutter.versionName
    }

    signingConfigs {
        if (hasReleaseKey) {
            // Resolve the secrets before entering the SigningConfig lambda.
            // Inside create(), an unqualified keyPassword binds to the
            // receiver's still-null property, and !! throws.
            val storePath = keystorePath!!
            val storePass = keystorePassword!!
            val aliasName = keyAliasName!!
            val keyPass = signingKeyPassword!!
            create("release") {
                storeFile = file(storePath)
                storePassword = storePass
                keyAlias = aliasName
                keyPassword = keyPass
            }
        }
    }

    buildTypes {
        release {
            // CI sets ANDROID_KEYSTORE_* from repository secrets and signs with that
            // stable key. A local build without those values still uses the debug
            // key so `flutter run --release` keeps working.
            signingConfig = if (hasReleaseKey) {
                signingConfigs.getByName("release")
            } else {
                signingConfigs.getByName("debug")
            }
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}

val repoRoot = rootProject.projectDir.parentFile.parentFile

tasks.register<Exec>("buildJmEngine") {
    workingDir = repoRoot
    commandLine("bash", "scripts/build-android-engine.sh")
    inputs.dir(repoRoot.resolve("engine"))
    outputs.file(layout.projectDirectory.file("libs/jmengine.aar"))
}

tasks.named("preBuild").configure {
    dependsOn("buildJmEngine")
}

dependencies {
    implementation(files("libs/jmengine.aar"))
}
