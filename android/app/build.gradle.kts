// Hestia - shared lists for small groups
// Copyright (C) 2026 Leproide
// Author: https://github.com/Leproide
// SPDX-License-Identifier: GPL-3.0-or-later
// This program is free software: you can redistribute it and/or modify it under
// the terms of the GNU General Public License as published by the Free Software
// Foundation, either version 3 of the License, or (at your option) any later version.

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}

// Release signing comes from environment variables (set by CI from secrets).
// Without them the release APK is built unsigned.
val ksPath: String? = System.getenv("HESTIA_KEYSTORE_PATH")
val ksPassword: String? = System.getenv("HESTIA_KEYSTORE_PASSWORD")
val ksAlias: String? = System.getenv("HESTIA_KEY_ALIAS")
val ksKeyPassword: String? = System.getenv("HESTIA_KEY_PASSWORD")
val hasSigning = listOf(ksPath, ksPassword, ksAlias, ksKeyPassword).all { !it.isNullOrBlank() }

android {
    namespace = "io.github.leproide.hestia"
    compileSdk = 37

    defaultConfig {
        applicationId = "io.github.leproide.hestia"
        minSdk = 26
        targetSdk = 36
        versionCode = 14
        versionName = "2.0.12"
    }

    signingConfigs {
        if (hasSigning) {
            create("release") {
                storeFile = file(ksPath!!)
                storePassword = ksPassword
                keyAlias = ksAlias
                keyPassword = ksKeyPassword
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            if (hasSigning) {
                signingConfig = signingConfigs.getByName("release")
            }
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
    }
}

dependencies {
    // Versions verified on developer.android.com (Nov 2026): Compose BOM 2026.09.00
    // (material3 1.4.0), activity 1.13.0 stable.
    implementation(platform("androidx.compose:compose-bom:2026.09.00"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.activity:activity-compose:1.13.0")
    // Google code scanner (ML Kit via Play services): scans the pairing QR
    // code without the CAMERA permission. Version 16.1.0 verified on
    // developers.google.com/ml-kit/release-notes (Nov 2026).
    implementation("com.google.android.gms:play-services-code-scanner:16.1.0")
}
