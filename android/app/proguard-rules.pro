# Hestia - R8 rules
# Author: https://github.com/Leproide
# SPDX-License-Identifier: GPL-3.0-or-later
# No reflection-based serialization is used (org.json is part of the platform),
# so the default optimized rules are sufficient.

# Open-source app: keep class and method names so crash reports from release
# builds are readable without a mapping file (code is still shrunk).
-dontobfuscate

# play-services-code-scanner 16.1.0 ships no consumer rules: with R8 full mode
# (default since AGP 9) GmsBarcodeScanning.getClient() throws a
# NullPointerException in release builds. Known issue:
# https://github.com/googlesamples/mlkit/issues/1018 (community workaround).
-keep class com.google.mlkit.** { *; }
-keep class com.google.android.gms.internal.mlkit_code_scanner.** { *; }
