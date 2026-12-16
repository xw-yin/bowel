// The Kotlin of the native module droidtv: an Android library, which mygo
// build adds to the app's Gradle build. The build sets its SDK levels, Java
// and Kotlin, and its dependency on MyGo's host library (dev.mygo).
plugins {
    id("com.android.library")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "com.github.oboo.moho.internal.droidtv"
}

dependencies {
    implementation("androidx.core:core:1.16.0")
}
