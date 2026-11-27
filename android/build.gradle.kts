// Hestia - shared lists for small groups
// Copyright (C) 2026 Leproide
// Author: https://github.com/Leproide
// SPDX-License-Identifier: GPL-3.0-or-later
// This program is free software: you can redistribute it and/or modify it under
// the terms of the GNU General Public License as published by the Free Software
// Foundation, either version 3 of the License, or (at your option) any later version.

// AGP 9.x compiles Kotlin itself ("built-in Kotlin"): no kotlin-android plugin.
// The Compose compiler plugin version also pins the Kotlin Gradle plugin
// version (2.2.10 = the default KGP shipped with AGP 9.0-9.5).
plugins {
    id("com.android.application") version "9.5.0" apply false
    id("org.jetbrains.kotlin.plugin.compose") version "2.2.10" apply false
}
